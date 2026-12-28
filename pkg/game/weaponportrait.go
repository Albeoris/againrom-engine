package game

import (
	"image"
	"image/color"
	"image/draw"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/catmullrom"
	"againrom/pkg/sim"
)

func (mw *mapWorld) reserveFace(id sim.EntityID) data.ItemCode {
	if p, ok := mw.weaponSwap.previous[id]; ok && !p.weapon.Empty() && mw.weaponSetsEnabled() {
		if m := mw.missionPartyMember(id); m != nil && !m.Mage {
			return mapload.ItemFace(mw.invParty.table, p.weapon)
		}
	}
	return 0
}

func reserveBounds(icon *image.RGBA) image.Rectangle {
	var used image.Rectangle
	for y := icon.Rect.Min.Y; y < icon.Rect.Max.Y; y++ {
		for x := icon.Rect.Min.X; x < icon.Rect.Max.X; x++ {
			if icon.Pix[icon.PixOffset(x, y)+3] > 0 {
				used = used.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return used
}

func weaponCornerArt(book, bow, sword image.Image) (image.Image, image.Image) {
	if book == nil {
		return nil, nil
	}
	var gold color.RGBA
	b := book.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(book.At(x, y)).(color.RGBA)
			if c.R >= c.G && int(c.G) > 2*int(c.B) && int(c.R)+int(c.G) > int(gold.R)+int(gold.G) {
				gold = c
			}
		}
	}
	if gold.R == 0 {
		return nil, nil
	}
	closed := image.NewRGBA(image.Rect(0, 0, 28, 32))
	open := image.NewRGBA(closed.Bounds())
	for i, picture := range []image.Image{bow, sword} {
		icon, _ := picture.(*image.RGBA)
		if icon == nil {
			return nil, nil
		}
		used := reserveBounds(icon)
		if used.Empty() {
			return nil, nil
		}
		const side = 24
		large := image.NewRGBA(image.Rect(0, 0, 2*side, 2*side))
		layer := image.NewRGBA(image.Rect(0, 0, side, side))
		scale := float64(2*side) / float64(max(used.Dx(), used.Dy()))
		catmullrom.Mitchell.Resample(large, icon.SubImage(used).(*image.RGBA), scale, 0, 0)
		catmullrom.Mitchell.Resample(layer, large, 0.5, 0, 0)
		paintCornerWeapon(closed, layer, gold, i == 0, 0)
		paintCornerWeapon(open, layer, gold, i == 0, 52)
	}
	return closed, open
}

func paintCornerWeapon(dst, layer *image.RGBA, gold color.RGBA, mirror bool, highlight int) {
	ink := image.NewRGBA(layer.Bounds())
	for y := range layer.Rect.Dy() {
		for x := range layer.Rect.Dx() {
			c := layer.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			dx := x
			if mirror {
				dx = layer.Rect.Max.X - 1 - x
			}
			light := 110 + 145*int(max(c.R, c.G, c.B))/int(c.A) + highlight
			alpha := min(255, int(c.A)*2)
			shade := func(ch uint8) uint8 {
				return uint8(min(255, int(ch)*light/255) * alpha / 255)
			}
			ink.SetRGBA(dx, y, color.RGBA{R: shade(gold.R), G: shade(gold.G), B: shade(gold.B), A: uint8(alpha)})
		}
	}
	at := ink.Bounds().Add(image.Pt(1, 2))
	draw.DrawMask(dst, at.Add(image.Pt(1, 1)), image.Black, image.Point{}, ink, image.Point{}, draw.Over)
	draw.Draw(dst, at, ink, image.Point{}, draw.Over)
}

// The wider end shows above the shoulder. The icon supplies both its
// orientation and its silhouette, including the hilt of a blade.
func backWeapon(body, icon *image.RGBA, female bool) *image.RGBA {
	if body == nil || icon == nil {
		return body
	}
	used := reserveBounds(icon)
	if used.Empty() {
		return body
	}
	w, h := used.Dx(), used.Dy()
	var top, bottom, diagonal, other int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			alpha := int(icon.Pix[icon.PixOffset(x+used.Min.X, y+used.Min.Y)+3])
			if y < h/2 {
				top += alpha
			} else {
				bottom += alpha
			}
			if (y < h/2) == (x < w/2) {
				diagonal += alpha
			} else {
				other += alpha
			}
		}
	}
	x0, y0 := 122, 28
	if female {
		x0, y0 = 118, 34
	}
	flipY := bottom > top
	flipX := flipY != (other > diagonal)
	out := image.NewRGBA(body.Bounds())
	for y := 0; y < min(h, 80-y0); y++ {
		for x := 0; x < w; x++ {
			ix, iy := x, y
			if flipX {
				ix = w - 1 - x
			}
			if flipY {
				iy = h - 1 - y
			}
			out.SetRGBA(x0-x, y0+y, icon.RGBAAt(ix+used.Min.X, iy+used.Min.Y))
		}
	}
	draw.Draw(out, out.Bounds(), body, body.Rect.Min, draw.Over)
	return out
}
