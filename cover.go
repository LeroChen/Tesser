// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

const thumbWidth = 768
const thumbHeight = 384

// Persist only the center-cropped preview, never the original path or its metadata.
func thumbnail(r io.Reader) (string, error) {
	const maxBytes = 24 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return "", errors.New("请选择不超过 24 MB 的图片。")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 {
		return "", errors.New("请选择有效的 PNG 或 JPEG 图片。")
	}
	if cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 32000000 {
		return "", errors.New("图片尺寸过大，请选择 3200 万像素以内的图片。")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("无法读取图片，请换一张试试。")
	}
	w, h := cfg.Width, cfg.Height
	if w > 2*h {
		w = h * 2
	} else {
		h = max(1, w/2)
	}
	x, y := (cfg.Width-w)/2, (cfg.Height-h)/2
	dst := image.NewRGBA(image.Rect(0, 0, thumbWidth, thumbHeight))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{237, 241, 249, 255}), image.Point{}, draw.Src)
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, image.Rect(x, y, x+w, y+h), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 88}); err != nil {
		return "", errors.New("无法生成缩略图。")
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

type coverPhoto struct {
	encoded string
	bitmap  *ui.Bitmap
}

func decodePhoto(s string) *coverPhoto {
	if s == "" || len(s) > 1<<20 {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != thumbWidth || cfg.Height != thumbHeight {
		return nil
	}
	img, err := ui.DecodeBitmap(b)
	if err != nil {
		return nil
	}
	return &coverPhoto{s, img}
}

func (d *desk) photo(h string) *coverPhoto {
	data := d.cfg.Computers[h].CoverJPEG
	if data == "" {
		return nil
	}
	if p := d.photos[h]; p != nil && p.encoded == data {
		return p
	}
	p := decodePhoto(data)
	d.photos[h] = p
	return p
}

func (d *desk) wallpaper(h string) *ui.Bitmap {
	if p := d.photo(h); p != nil {
		return p.bitmap
	}
	return covers[coverIndex(d.name(h), d.cfg.Computers[h].Cover)]
}

func (d *desk) changeCover(h string, cover int, photo string) {
	c := d.cfg.Computers[h]
	c.Cover, c.CoverJPEG = cover, photo
	delete(d.photos, h)
	d.cfg.Computers[h] = c
	d.revision.Update(func(i int) int { return i + 1 })
	d.save()
}

// The file picker belongs to this editor instance. Ignore late results after
// navigating away, or after choosing a built-in cover.
func (d *desk) photoPicker(busy *ui.Signal[bool]) (func(), func()) {
	var generation int
	cancel := func() { generation++; busy.Set(false) }
	ui.OnCleanup(func() { generation++ })
	selectFile := func() {
		if busy.Peek() || d.win == nil {
			return
		}
		busy.Set(true)
		generation++
		id := generation
		d.clearError()
		win := d.win
		go func() {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选取设备封面", ButtonLabel: "使用图片", Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}}})
			var data, msg string
			if err != nil {
				msg = "无法打开图片选择器。"
			} else if len(paths) > 0 {
				f, e := os.Open(paths[0])
				if e != nil {
					msg = "无法打开图片。"
				} else {
					data, e = thumbnail(f)
					f.Close()
					if e != nil {
						msg = e.Error()
					}
				}
			}
			win.Update(func() {
				if id != generation {
					return
				}
				busy.Set(false)
				if msg != "" {
					d.notice.Set(msg)
					return
				}
				if data != "" {
					d.draftPhoto.Set(decodePhoto(data))
				}
			})
		}()
	}
	return selectFile, cancel
}
