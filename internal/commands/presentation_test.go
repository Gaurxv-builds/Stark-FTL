package commands

import (
	"strings"
	"testing"

	"EverythingSuckz/fsb/internal/cloud"
	"github.com/gotd/td/tg"
)

func TestWelcomeRoles(t *testing.T) {
	for _, tc := range []struct {
		name string
		allowed, upload, owner bool
		want, absent string
	}{
		{"guest", false, false, false, "/request", "/files"},
		{"reader", true, false, false, "Read-only", "Send or forward"},
		{"uploader", true, true, false, "Upload enabled", "/adduser"},
		{"owner", true, true, true, "/adduser", "Access: Authorized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := welcomeText("Stark",tc.allowed,tc.upload,tc.owner,"https://example.com/source")
			if !strings.Contains(got,"Stark") || !strings.Contains(got,brandFooter) || !strings.Contains(got,tc.want) || strings.Contains(got,tc.absent) || !strings.Contains(got,"https://example.com/source") {
				t.Fatalf("Unexpected welcome: %s",got)
			}
		})
	}
}

func TestFilePresentation(t *testing.T) {
	f := cloud.File{ID: 17, Name: "video.mkv", Size: 4*1024*1024*1024}
	for _, shared := range []bool{false,true} {
		link := "https://example.com/cloud/link/example/video.mkv"
		if shared { link = "https://example.com/cloud/share/example" }
		stream,download := "https://example.com/s/Ab12Z9/video.mkv", "https://example.com/d/Ab12Z9/video.mkv"
		if shared {stream,download=link+"?watch=true",link+"?d=true"}
		text, keyboard := filePresentation(f,stream,download,shared)
		if !strings.Contains(text, "4.00 GB") || !strings.Contains(text,download) { t.Fatal(text) }
		if !strings.Contains(text,"Anyone with this link") || strings.Contains(text,"Expires in 24 hours") != shared { t.Fatal(text) }
		if !shared && !strings.Contains(text,"No sign-in required") { t.Fatal(text) }
		if len(keyboard.Rows)!=1 || len(keyboard.Rows[0].Buttons)!=2 { t.Fatal("Expected two buttons") }
		for i, want := range []string{stream,download} {
			btn,ok := keyboard.Rows[0].Buttons[i].(*tg.KeyboardButtonURL)
			if !ok || btn.URL!=want { t.Fatalf("Button %d invalid",i) }
		}
	}
}
