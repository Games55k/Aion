package frontend

import (
	"bytes"
	"errors"
	"image"
	"io"
	"path/filepath"
	"slices"

	"aion/backend/model"
	"aion/backend/store"

	"github.com/egoist/mygo/ui"
)

var errPreviewTooLarge = errors.New("image exceeds preview resource limit")

const (
	maxBitmapCacheEntries = 16
	maxBitmapCacheBytes   = 32 << 20
	maxPreviewSide        = 1024
	maxPreviewFileBytes   = 32 << 20
	maxPreviewPixels      = 32 << 20
)

func (w *Workbench) AttachmentBitmap(att model.Attachment) *ui.Bitmap {
	if !IsImageAttachment(att) || w.IsRestoring() {
		return nil
	}
	if bmp := w.bitmapCache[att.ID]; bmp != nil {
		touchLRU(&w.bitmapOrder, att.ID)
		return bmp
	}
	if w.bitmapFailed[att.ID] || w.bitmapLoading {
		return nil
	}
	name := att.StorageName
	if !store.SafeFileName(name) || name != filepath.Base(name) {
		w.bitmapFailed[att.ID] = true
		return nil
	}
	path := filepath.Join(w.app.DataDir(), "attachments", name)
	taskID, epoch := w.selectedTaskID, w.currentDataEpoch()
	load := w.bitmapLoader
	if load == nil {
		load = loadAttachmentPreview
	}
	apply := func(bmp *ui.Bitmap, err error) {
		w.bitmapLoading = false
		if w.IsRestoring() || epoch != w.currentDataEpoch() || taskID != w.selectedTaskID {
			return
		}
		if !slices.ContainsFunc(w.detailAttachments, func(cur model.Attachment) bool { return cur.ID == att.ID && cur.StorageName == name }) {
			return
		}
		if err != nil || !w.cacheBitmap(att.ID, bmp) {
			w.bitmapFailed[att.ID] = true
		}
	}
	w.bitmapLoading = true
	if dispatch := w.host.Dispatch; dispatch != nil {
		w.taskWG.Go(func() { bmp, err := load(path); dispatch(func() { apply(bmp, err) }) })
		return nil
	}
	apply(load(path))
	return w.bitmapCache[att.ID]
}

func bitmapBytes(bmp *ui.Bitmap) int64 {
	if bmp == nil {
		return 0
	}
	w, h := bmp.Size()
	var size int64
	for w > 0 && h > 0 {
		size += int64(w) * int64(h) * 4
		if w == 1 && h == 1 {
			break
		}
		w, h = (w+1)/2, (h+1)/2
	}
	return size
}

func (w *Workbench) cacheBitmap(id string, bmp *ui.Bitmap) bool {
	size := bitmapBytes(bmp)
	if size <= 0 || size > maxBitmapCacheBytes {
		return false
	}
	if _, exists := w.bitmapCache[id]; exists {
		delete(w.bitmapCache, id)
		w.bitmapOrder = slices.DeleteFunc(w.bitmapOrder, func(s string) bool { return s == id })
	}
	var total int64
	for _, cached := range w.bitmapCache {
		total += bitmapBytes(cached)
	}
	for len(w.bitmapCache) >= maxBitmapCacheEntries || total+size > maxBitmapCacheBytes {
		if len(w.bitmapOrder) == 0 {
			clear(w.bitmapCache)
			break
		}
		oldest := w.bitmapOrder[0]
		w.bitmapOrder = w.bitmapOrder[1:]
		total -= bitmapBytes(w.bitmapCache[oldest])
		delete(w.bitmapCache, oldest)
	}
	w.bitmapCache[id] = bmp
	w.bitmapOrder = append(w.bitmapOrder, id)
	return true
}

func loadAttachmentPreview(path string) (*ui.Bitmap, error) {
	f, err := openPreviewFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return nil, err
	} else if !st.Mode().IsRegular() || st.Size() > maxPreviewFileBytes {
		return nil, errPreviewTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, maxPreviewFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxPreviewFileBytes {
		return nil, errPreviewTooLarge
	}
	return decodeAttachmentPreviewBitmap(data)
}

func decodeAttachmentPreviewBitmap(data []byte) (*ui.Bitmap, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > maxPreviewPixels/int64(cfg.Height) {
		return nil, errPreviewTooLarge
	}
	return ui.DecodeBitmapScaled(data, maxPreviewSide)
}
