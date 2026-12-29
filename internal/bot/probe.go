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

// 1 MB holds the track list of almost every MKV; big MP4 headers get one retry with 4 MB.
var probeSizes = []int{1 << 20, 4 << 20}

var (
	probeSem = make(chan struct{}, 2) // at most 2 mediainfo reads at once (low memory)
	probing  sync.Map
	probeBad sync.Map // file id -> time of a failed read; do not retry for a day
)

// captionFI builds the caption from known file info.
func (a *App) captionFI(m *db.Media, fi names.FileInfo) string { return a.captionWith(m, &fi) }

// Small in-memory cache (RAM only, nothing is written to the database). Lost on restart.
var (
	metaMu    sync.Mutex
	metaCache = map[string]names.FileInfo{}
	metaOrder []string
)

const metaCap = 500 // about 100 KB

func cacheGet(id string) (names.FileInfo, bool) {
	metaMu.Lock()
	defer metaMu.Unlock()
	fi, ok := metaCache[id]
	return fi, ok
}

func cachePut(id string, fi names.FileInfo) {
	metaMu.Lock()
	defer metaMu.Unlock()
	if _, ok := metaCache[id]; !ok {
		metaOrder = append(metaOrder, id)
		if len(metaOrder) > metaCap {
			delete(metaCache, metaOrder[0])
			metaOrder = metaOrder[1:]
		}
	}
	metaCache[id] = fi
}

// exactInfo returns what mediainfo found earlier for this file (this run only).
func (a *App) exactInfo(m *db.Media) (names.FileInfo, bool) { return cacheGet(m.FileID) }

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
	if t, bad := probeBad.Load(f.FileID); bad && time.Since(t.(time.Time)) < 24*time.Hour {
		return
	}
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
	var fi names.FileInfo
	ok := false
	for _, n := range probeSizes {
		head, derr := a.T.DownloadHead(msg, n)
		if len(head) == 0 {
			a.logf("probe %q: no data: %v", f.FileName, derr)
			break
		}
		if fi, ok = probeFile(head, f.FileName); ok || len(head) < n {
			break // read fine, or the whole file is smaller than the window
		}
	}
	if !ok {
		probeBad.Store(f.FileID, time.Now()) // keep the name-based caption; cache nothing
		return
	}
	cachePut(f.FileID, fi)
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
