package bot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/gotd/td/tg"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
)

const probeHead = 6 << 20 // first 6 MB holds the track list of MKV / faststart MP4

var (
	probeSem = make(chan struct{}, 2) // at most 2 mediainfo reads at once (low memory)
	probing  sync.Map
)

// captionFI builds the caption from known file info.
func (a *App) captionFI(m *db.Media, fi names.FileInfo) string { return a.captionWith(m, &fi) }

// exactInfo returns the cached mediainfo result for a file, if we already read it.
func (a *App) exactInfo(m *db.Media) (names.FileInfo, bool) {
	ctx, cancel := context.WithTimeout(a.ctx(), 3*time.Second)
	defer cancel()
	if fm, ok := db.GetFileMeta(ctx, m.FileID); ok {
		return names.FileInfo{Quality: fm.Quality, Lang: fm.Lang, Sub: fm.Sub}, true
	}
	return names.FileInfo{}, false
}

// deliver sends a stored file to a user. If the file was never read before, it is sent with the
// name-based caption first; then mediainfo reads the real tracks and the caption is corrected.
func (a *App) deliver(user int64, f *db.Media, protect bool) (int, error) {
	fi, exact := a.exactInfo(f)
	var capt string
	if exact {
		capt = a.captionFI(f, fi)
	} else {
		capt = a.caption(f)
	}
	id, err := a.T.SendCached(user, f.FileID, capt, nil, SendOpts{Protect: protect})
	if err == nil && !exact && id != 0 {
		go a.probeAndEdit(user, id, *f)
	}
	return id, err
}

func (a *App) probeAndEdit(user int64, msgID int, f db.Media) {
	if _, loaded := probing.LoadOrStore(f.FileID, true); loaded {
		return
	}
	defer probing.Delete(f.FileID)
	select {
	case probeSem <- struct{}{}:
		defer func() { <-probeSem }()
	case <-time.After(20 * time.Second):
		return
	}
	msg, err := a.T.GetMessage(user, msgID)
	if err != nil {
		a.logf("probe: get message: %v", err)
		return
	}
	head, err := a.T.DownloadHead(msg, probeHead)
	if len(head) == 0 {
		a.logf("probe %q: no data: %v", f.FileName, err)
		return
	}
	fi, ok := probeFile(head, f.FileName)
	if !ok {
		return // keep the name-based caption; do not cache a guess
	}
	ctx, cancel := context.WithTimeout(a.ctx(), 5*time.Second)
	db.SaveFileMeta(ctx, db.FileMeta{ID: f.FileID, Quality: fi.Quality, Lang: fi.Lang, Sub: fi.Sub})
	cancel()
	_ = a.T.Edit(user, msgID, a.captionFI(&f, fi), nil) // "not modified" and deleted messages are fine
}

// probeFile runs mediainfo on the head bytes (temp file, always removed).
func probeFile(head []byte, name string) (names.FileInfo, bool) {
	tmp, err := os.CreateTemp("", "pr-*"+filepath.Ext(name))
	if err != nil {
		return names.FileInfo{}, false
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(head)
	tmp.Close()
	if werr != nil {
		return names.FileInfo{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "mediainfo", "--Output=JSON", tmp.Name()).Output()
	if err != nil && len(out) == 0 {
		return names.FileInfo{}, false
	}
	return names.FromMediaInfo(out, name)
}

var errNoPrivate = errors.New("only private chats")

// GetMessage fetches one message of a private chat (gives a fresh file reference).
func (t *TG) GetMessage(chat int64, id int) (*tg.Message, error) {
	if chat < 0 {
		return nil, errNoPrivate
	}
	ctx, cancel := context.WithTimeout(t.Ctx, 15*time.Second)
	defer cancel()
	res, err := t.API.MessagesGetMessages(ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: id}})
	if err != nil {
		return nil, err
	}
	var list []tg.MessageClass
	switch v := res.(type) {
	case *tg.MessagesMessages:
		list = v.Messages
	case *tg.MessagesMessagesSlice:
		list = v.Messages
	}
	for _, m := range list {
		if mm, ok := m.(*tg.Message); ok {
			return mm, nil
		}
	}
	return nil, errors.New("message not found")
}
