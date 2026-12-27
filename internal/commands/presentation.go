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
func filePresentation(f cloud.File, link string, shared bool) (string, *tg.ReplyInlineMarkup) {
	download := link + "?d=true"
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
	access := fmt.Sprintf("🔐 ᴀᴄᴄᴇꜱꜱ: Private\nSign in using /web.\n/share %d — Create a 24-hour share link.", f.ID)
	if shared {
		access = "🔓 ᴀᴄᴄᴇꜱꜱ: Shareable · Expires in 24 hours\nAnyone with this link can access the file."
	}
	body := fmt.Sprintf("⛓️‍💥 ᴅᴏᴡɴʟᴏᴀᴅ / ꜱᴛʀᴇᴀᴍ ʟɪɴᴋꜱ\n\n📝 ꜰɪʟᴇɴᴀᴍᴇ: %s\n📂 ꜱɪᴢᴇ: %s\n\n🔰 ᴅᴅʟ: %s\n\n%s\n\n%s", name, size, download, access, brandFooter)
	return body, &tg.ReplyInlineMarkup{Rows: []tg.KeyboardButtonRow{
		{Buttons: []tg.KeyboardButtonClass{
			&tg.KeyboardButtonURL{Text: "🌐 ꜱᴛʀᴇᴀᴍ", URL: link},
			&tg.KeyboardButtonURL{Text: "💾 ᴅᴏᴡɴʟᴏᴀᴅ", URL: download},
		}},
	}}
}

func replyFile(ctx *ext.Context, u *ext.Update, f cloud.File) {
	link := fmt.Sprintf("%s/cloud/file/%d", strings.TrimRight(config.ValueOf.Host, "/"), f.ID)
	replyFileCard(ctx, u, f, link, false)
}

func replyFileCard(ctx *ext.Context, u *ext.Update, f cloud.File, link string, shared bool) {
	body, markup := filePresentation(f, link, shared)
	_, _ = ctx.Reply(u, ext.ReplyTextString(body), &ext.ReplyOpts{NoWebpage: true, Markup: markup})
}
