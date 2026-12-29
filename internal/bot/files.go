package bot

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
)

func envOn(key string, def bool) bool {
	v := strings.ToUpper(os.Getenv(key))
	if v == "" {
		return def
	}
	return v == "ON" || v == "TRUE" || v == "1" || v == "YES"
}

type batchItem struct {
	Title   string `json:"title"`
	Size    int64  `json:"size"`
	Caption string `json:"caption"`
	FileID  string `json:"file_id"`
	Protect bool   `json:"protect"`
}

// caption builds the caption of a delivered file from the file name (fast guess).
func (a *App) caption(m *db.Media) string { return a.captionWith(m, nil) }

// captionWith uses real file info when given (from mediainfo), else guesses from the name.
func (a *App) captionWith(m *db.Media, fi *names.FileInfo) string {
	capt := m.Caption
	if a.C.CustomFileCaption != "" || script.CustomFileCaption != "" {
		tpl := a.C.CustomFileCaption
		if tpl == "" {
			tpl = script.CustomFileCaption
		}
		if fi == nil {
			g := names.Info(m.FileName, m.Caption)
			fi = &g
		}
		capt = script.Named(tpl, map[string]string{
			"file_name": escape(m.FileName), "file_size": names.Size(m.FileSize), "file_caption": m.Caption,
			"quality": escape(fi.Quality), "lang": escape(fi.Lang), "sub": escape(fi.Sub),
		})
	}
	if capt == "" {
		capt = escape(m.FileName)
	}
	return capt
}

// sendStored sends a stored file to a user's PM and returns the new message id.
func (a *App) sendStored(user int64, m *db.Media, protect bool) (int, error) {
	return a.deliver(user, m, protect)
}

const deleteWarn = "<blockquote><b><u>❗️❗️❗️IMPORTANT❗️️❗️❗️</u></b>\n\n⚠️ File will be deleted in %d Mins\n\n📌 Save or forward it.</blockquote>"

// autoDeleteFile deletes a delivered file after delay seconds, with a heads-up notice (blocking: run in a goroutine).
func (a *App) autoDeleteFile(chat int64, msgID int, delay int) {
	if delay <= 0 || msgID == 0 {
		return
	}
	warn, _ := a.T.Send(chat, fmt.Sprintf(deleteWarn, delay/60),
		Keyboard{Row(CB("🗑 Delete Now", fmt.Sprintf("deln#%d#%d", chat, msgID)))}, SendOpts{ReplyTo: msgID})
	time.Sleep(time.Duration(delay) * time.Second)
	_ = a.T.Delete(chat, msgID)
	if warn != 0 {
		_ = a.T.Edit(chat, warn, "<b>✅ Yᴏᴜʀ File ɪs sᴜᴄᴄᴇssғᴜʟʟʏ ᴅᴇʟᴇᴛᴇᴅ</b>", nil)
	}
}

func (a *App) autoDeleteResult(chat int64, msgID int, delay time.Duration) {
	time.Sleep(delay)
	_ = a.T.EditMarkup(chat, msgID, nil)
	_ = a.T.Delete(chat, msgID)
}

func (a *App) deleteLater(delay time.Duration, chat int64, ids ...int) {
	go func() {
		time.Sleep(delay)
		_ = a.T.Delete(chat, ids...)
	}()
}
