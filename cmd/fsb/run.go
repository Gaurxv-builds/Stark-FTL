package main

import (
	"EverythingSuckz/fsb/config"
	"EverythingSuckz/fsb/internal/bot"
	"EverythingSuckz/fsb/internal/cache"
 "EverythingSuckz/fsb/internal/cloud"
 "os"
 "io"
 "strconv"
 "strings"
	"EverythingSuckz/fsb/internal/routes"
	"EverythingSuckz/fsb/internal/stats"
	"EverythingSuckz/fsb/internal/types"
	"EverythingSuckz/fsb/internal/utils"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

var runCmd = &cobra.Command{
	Use:                "run",
	Short:              "Run the bot with the given configuration.",
	DisableSuggestions: false,
	Run:                runApp,
}

func runApp(cmd *cobra.Command, args []string) {
	// initialize logger early so config loading is logged to file
	utils.InitLogger(false)
	config.Load(utils.Logger, cmd)
	// reinitialize with correct dev mode
	utils.InitLogger(config.ValueOf.Dev)
	utils.InitSendPacer(time.Duration(config.ValueOf.SendDelayMs) * time.Millisecond)
	log := utils.Logger
	mainLogger := log.Named("Main")
	mainLogger.Info("Starting server")
 if !strings.HasPrefix(os.Getenv("CLOUD_SOURCE_URL"),"https://"){log.Fatal("CLOUD_SOURCE_URL must point to the matching source release")}
 storageID,err:=strconv.ParseInt(os.Getenv("CLOUD_STORAGE_CHANNEL"),10,64)
 if err!=nil {log.Fatal("CLOUD_STORAGE_CHANNEL must be supplied")}
 owner:=config.ValueOf.OwnerID
 if owner==0 && len(config.ValueOf.AllowedUsers)>0 {owner=config.ValueOf.AllowedUsers[0]}
 var seed []int64
 for _,v:=range strings.Split(os.Getenv("CLOUD_INITIAL_UPLOAD_USERS"),","){if strings.TrimSpace(v)==""{continue};id,e:=strconv.ParseInt(strings.TrimSpace(v),10,64);if e!=nil||id<=0{log.Fatal("invalid CLOUD_INITIAL_UPLOAD_USERS")};seed=append(seed,id)}
 path:=os.Getenv("CLOUD_DB_PATH");if path==""{path="/data/stark-cloud.db"}
 cloud.DB,err=cloud.Open(path,owner,config.ValueOf.LogChannelID,cloud.Bare(storageID),seed)
 if err!=nil {log.Fatal("Cannot initialize cloud database",zap.Error(err))}
 defer cloud.DB.Close()
 go func(){ticker:=time.NewTicker(time.Hour);defer ticker.Stop();for range ticker.C{cloud.DB.Prune()}}()
 if config.ValueOf.UserSession!=""||len(config.ValueOf.MultiTokens)!=0{log.Fatal("Stark Cloud requires single bot and no user session")}
 
	router := getRouter(log)

	mainBot, err := bot.StartClient(log)
	if err != nil {
		log.Sugar().Fatalf("Failed to start main bot: %v", err)
	}
	cache.InitCache(log)
	workers, err := bot.StartWorkers(log)
	if err != nil {
		log.Sugar().Fatalf("Failed to start workers: %v", err)
	}
	workers.AddDefaultClient(mainBot, mainBot.Self)
	bot.StartUserBot(log)
	mainLogger.Info("Server started", zap.Int("port", config.ValueOf.Port))
	mainLogger.Info("File Stream Bot", zap.String("version", versionString))
	mainLogger.Sugar().Infof("Server is running at %s", config.ValueOf.Host)
	err = router.Run(fmt.Sprintf(":%d", config.ValueOf.Port))
	if err != nil {
		mainLogger.Sugar().Fatalf("Server failed to start: %v", err)
	}
}

func getRouter(log *zap.Logger) *gin.Engine {
	if config.ValueOf.Dev {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
 router.Use(gin.RecoveryWithWriter(io.Discard))
	router.Use(gin.ErrorLogger())
	router.GET("/", func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, types.RootResponse{
			Message: "Server is running.",
			Ok:      true,
			Uptime:  utils.TimeFormat(uint64(time.Since(stats.StartTime).Seconds())),
			Version: versionString,
		})
	})
	routes.Load(log, router)
	return router
}
