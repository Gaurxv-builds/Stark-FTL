package commands

import (
	"fmt"
	"os"
	"strings"

	"EverythingSuckz/fsb/internal/cloud"

	"github.com/celestix/gotgproto/dispatcher"
	"github.com/celestix/gotgproto/dispatcher/handlers"
	"github.com/celestix/gotgproto/ext"
	"github.com/gotd/td/tg"
)

const brandFooter = "✨ ᴘᴏᴡᴇʀᴇᴅ ʙʏ ɢᴀᴜʀxᴠ ᴠᴇʀꜱᴇ"

func (m *command) LoadStart(d dispatcher.Dispatcher) {
	log := m.log.Named("start")
	defer log.Sugar().Info("Loaded")
	for _, name := range []string{"start", "help"} {
		h := handlers.NewCommand(name, start)
		h.Outgoing = false
		d.AddHandler(h)
	}
}

func welcomeText(name string, allowed, upload, owner bool, source string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = "there"
	}
	if chars := []rune(name); len(chars) > 64 {
		name = string(chars[:64])
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🚀 ᴡᴇʟᴄᴏᴍᴇ, %s!\n\n☁️ You're using ꜱᴛᴀʀᴋ ᴄʟᴏᴜᴅ — your private file-to-link service.\n\n", name)
	if !allowed {
		b.WriteString("🔒 ᴀᴄᴄᴇꜱꜱ ʀᴇꜱᴛʀɪᴄᴛᴇᴅ\n\nThis service is available to authorized users only.\n/request — Request access from the owner\n")
	} else {
		b.WriteString("📂 ʜᴏᴡ ɪᴛ ᴡᴏʀᴋꜱ\n\n")
		if upload {
			b.WriteString("• Send or forward a file.\n• Generate download and streaming links.\n")
		}
		b.WriteString("• Browse and search stored files.\n\n⚡ ǫᴜɪᴄᴋ ᴄᴏᴍᴍᴀɴᴅꜱ\n\n/files — Browse files\n/search — Search files\n/recent — Recent uploads\n/web — Open dashboard\n/link ID — Get a direct link (no sign-in)\n/share — Generate a 24-hour share link\n/help — View all commands\n")
		if owner {
			b.WriteString("\n🛡️ ᴏᴡɴᴇʀ ᴄᴏɴᴛʀᴏʟꜱ\n\n/adduser — Authorize a user\n/removeuser — Revoke access\n/permissions — Set upload permissions\n/users — List authorized users\n/requests — Review access requests\n/reject — Reject an access request\n/channels — List channels\n/addchannel — Register a channel\n/storage — Change storage channel\n/sync — Import or resume file indexing\n/unlink ID — Revoke permanent file link\n/settings — Channel settings\n/stats — Server statistics\n")
			b.WriteString("\n🔐 Access: Owner · Upload enabled\n")
		} else if upload {
			b.WriteString("\n🔐 Access: Authorized · Upload enabled\n")
		} else {
			b.WriteString("\n🔐 Access: Authorized · Read-only\n")
		}
	}
	b.WriteString("\n" + brandFooter)
	if source != "" {
		b.WriteString("\nSource: " + source)
	}
	return b.String()
}

func start(ctx *ext.Context, u *ext.Update) error {
	if u.EffectiveMessage == nil || u.EffectiveMessage.Message == nil || u.EffectiveMessage.Out {
		return dispatcher.EndGroups
	}
	peer, ok := u.EffectiveMessage.PeerID.(*tg.PeerUser)
	if !ok {
		return dispatcher.EndGroups
	}
	name := ""
	if user := u.EffectiveUser(); user != nil {
		name = user.Username
		if name == "" {
			name = user.FirstName
		}
	}
	id := peer.UserID
	allowed := cloud.DB != nil && cloud.DB.Allowed(id, false)
	upload := allowed && cloud.DB.Allowed(id, true)
	owner := allowed && cloud.DB.Owner(id)
	reply(ctx, u, welcomeText(name, allowed, upload, owner, os.Getenv("CLOUD_SOURCE_URL")))
	return dispatcher.EndGroups
}
