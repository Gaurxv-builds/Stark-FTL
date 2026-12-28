package commands

import (
	"fmt"
	"strings"

	"EverythingSuckz/fsb/config"
	"EverythingSuckz/fsb/internal/cloud"
	"EverythingSuckz/fsb/internal/stats"

	"github.com/celestix/gotgproto/ext"
	"github.com/gotd/td/tg"
)

// Each button uses a URL, not a callback, so Telegram can open it directly.
func filePresentation(f cloud.File, stream, download string, shared bool) (string, *tg.ReplyInlineMarkup) {
	name := strings.Join(strings.Fields(f.Name), " ")
	if name == "" {
		name = "Unnamed file"
	}
	if chars := []rune(name); len(chars) > 255 {
		name = string(chars[:255]) + "…"
	}
	size := stats.FormatBytes(f.Size)
	if f.Size <= 0 {
		size = "Unknown"
	}
	access := "🔓 ᴀᴄᴄᴇꜱꜱ: Link holders · No sign-in required\nAnyone with this link can access the file."
	if shared {
		access = "🔓 ᴀᴄᴄᴇꜱꜱ: Shareable · Expires in 24 hours\nAnyone with this link can access the file."
	}
	body := fmt.Sprintf("⛓️‍💥 ᴅᴏᴡɴʟᴏᴀᴅ / ꜱᴛʀᴇᴀᴍ ʟɪɴᴋꜱ\n\n📝 ꜰɪʟᴇɴᴀᴍᴇ: %s\n📂 ꜱɪᴢᴇ: %s\n🆔 ꜰɪʟᴇ ɪᴅ: %d\n\n🔰 ᴅᴅʟ: %s\n\n%s\n\n%s", name, size, f.ID, download, access, brandFooter)
	return body, &tg.ReplyInlineMarkup{Rows: []tg.KeyboardButtonRow{
		{Buttons: []tg.KeyboardButtonClass{
			&tg.KeyboardButtonURL{Text: "🌐 ꜱᴛʀᴇᴀᴍ", URL: stream},
			&tg.KeyboardButtonURL{Text: "💾 ᴅᴏᴡɴʟᴏᴀᴅ", URL: download},
		}},
	}}
}

func replyFile(ctx *ext.Context, u *ext.Update, f cloud.File) {
	peer, ok := u.EffectiveMessage.PeerID.(*tg.PeerUser)
	if !ok {
		return
	}
	token, err := cloud.DB.PublicLink(peer.UserID, f.ID)
	if err != nil {
		reply(ctx, u, fmt.Sprintf("File #%d is saved. Use /link %d to retry link generation.", f.ID, f.ID))
		return
	}
	host := strings.TrimRight(config.ValueOf.Host, "/")
	body, markup := filePresentation(f, host+cloud.StreamPath(token,f), host+cloud.DownloadPath(token,f), false)
	_, _ = ctx.Reply(u, ext.ReplyTextString(body), &ext.ReplyOpts{NoWebpage: true, Markup: markup})
}

func replyFileCard(ctx *ext.Context, u *ext.Update, f cloud.File, link string, shared bool) {
	body, markup := filePresentation(f, link+"?watch=true", link+"?d=true", shared)
	_, _ = ctx.Reply(u, ext.ReplyTextString(body), &ext.ReplyOpts{NoWebpage: true, Markup: markup})
}
