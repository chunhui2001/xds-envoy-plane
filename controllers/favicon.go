package controllers

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
)

const (
	maxFaviconSize      = 128 * 1024
	maxFaviconDimension = 4096
)

var faviconSizes = []int{16, 32, 48, 64, 128, 256}

func readFaviconUpload(file *multipart.FileHeader) ([]byte, string, error) {
	if file.Size <= 0 || file.Size > maxFaviconSize {
		return nil, "", fmt.Errorf("图标文件大小必须在 1 字节到 %d 字节之间", maxFaviconSize)
	}

	src, err := file.Open()
	if err != nil {
		return nil, "", fmt.Errorf("读取图标文件失败: %w", err)
	}
	defer src.Close()

	data, err := io.ReadAll(io.LimitReader(src, maxFaviconSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取图标文件失败: %w", err)
	}
	if len(data) == 0 || len(data) > maxFaviconSize {
		return nil, "", fmt.Errorf("图标文件大小不能超过 %d 字节", maxFaviconSize)
	}

	converted, err := convertFavicon(filepath.Ext(file.Filename), data)
	if err != nil {
		return nil, "", err
	}
	return converted, "image/x-icon", nil
}

func convertFavicon(extension string, data []byte) ([]byte, error) {
	switch strings.ToLower(extension) {
	case ".png":
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, errors.New("文件不是有效的 PNG 图片")
		}
		if err := validateFaviconDimensions(config.Width, config.Height); err != nil {
			return nil, err
		}
		src, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, errors.New("文件不是有效的 PNG 图片")
		}
		return encodeFaviconICO(src)
	case ".svg":
		icon, err := readSVGIcon(data)
		if err != nil {
			return nil, err
		}
		src, err := renderSVGIcon(icon)
		if err != nil {
			return nil, err
		}
		return encodeFaviconICO(src)
	case ".ico":
		if err := validateICO(data); err != nil {
			return nil, err
		}
		return data, nil
	default:
		return nil, errors.New("仅支持 PNG、SVG 或 ICO 格式的图标文件")
	}
}

func validateFaviconDimensions(width, height int) error {
	if width <= 0 || height <= 0 || width > maxFaviconDimension || height > maxFaviconDimension {
		return fmt.Errorf("图片尺寸必须在 1 到 %d 像素之间", maxFaviconDimension)
	}
	return nil
}

func readSVGIcon(data []byte) (*oksvg.SvgIcon, error) {
	if bytes.Contains(bytes.ToUpper(data), []byte("<!DOCTYPE")) {
		return nil, errors.New("SVG 文件不能包含 DOCTYPE 声明")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	rootFound := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) && rootFound {
			break
		}
		if err != nil {
			return nil, errors.New("文件内容不是有效的 SVG")
		}
		if root, ok := token.(xml.StartElement); ok && !rootFound {
			if root.Name.Local != "svg" {
				return nil, errors.New("文件内容与 SVG 格式不匹配")
			}
			rootFound = true
		}
	}

	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.StrictErrorMode)
	if err != nil {
		return nil, fmt.Errorf("SVG 图标无法转换: %w", err)
	}
	if err := validateFaviconDimensions(int(icon.ViewBox.W), int(icon.ViewBox.H)); err != nil {
		return nil, errors.New("SVG 必须包含有效且不超过 4096 像素的 viewBox 或宽高")
	}
	return icon, nil
}

func renderSVGIcon(icon *oksvg.SvgIcon) (*image.RGBA, error) {
	const canvasSize = 256
	dst := image.NewRGBA(image.Rect(0, 0, canvasSize, canvasSize))
	viewBox := icon.ViewBox
	scale := min(float64(canvasSize)/viewBox.W, float64(canvasSize)/viewBox.H)
	width, height := viewBox.W*scale, viewBox.H*scale
	icon.SetTarget((canvasSize-width)/2, (canvasSize-height)/2, width, height)
	scanner := rasterx.NewScannerGV(canvasSize, canvasSize, dst, dst.Bounds())
	icon.Draw(rasterx.NewDasher(canvasSize, canvasSize, scanner), 1)
	return dst, nil
}

func encodeFaviconICO(src image.Image) ([]byte, error) {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if err := validateFaviconDimensions(width, height); err != nil {
		return nil, err
	}
	if largest := max(width, height); largest > 256 {
		scale := 256.0 / float64(largest)
		scaledWidth := max(1, int(float64(width)*scale+0.5))
		scaledHeight := max(1, int(float64(height)*scale+0.5))
		scaled := image.NewRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, bounds, xdraw.Over, nil)
		src = scaled
		bounds = scaled.Bounds()
		width, height = scaledWidth, scaledHeight
	}

	frames := make([]icoFrame, 0, len(faviconSizes))
	for _, size := range faviconSizes {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		scale := min(float64(size)/float64(width), float64(size)/float64(height))
		scaledWidth := max(1, int(float64(width)*scale+0.5))
		scaledHeight := max(1, int(float64(height)*scale+0.5))
		scaled := image.NewRGBA(image.Rect(0, 0, scaledWidth, scaledHeight))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, bounds, xdraw.Over, nil)
		offset := image.Pt((size-scaledWidth)/2, (size-scaledHeight)/2)
		draw.Draw(dst, image.Rectangle{Min: offset, Max: offset.Add(scaled.Bounds().Size())}, scaled, image.Point{}, draw.Over)

		var encoded bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.BestCompression}
		if err := encoder.Encode(&encoded, dst); err != nil {
			return nil, fmt.Errorf("编码 ICO 图标失败: %w", err)
		}
		frames = append(frames, icoFrame{size: size, data: encoded.Bytes()})
	}

	for len(frames) >= 3 {
		ico := makeICO(frames)
		if len(ico) <= maxFaviconSize {
			return ico, nil
		}
		frames = frames[:len(frames)-1]
	}
	return nil, fmt.Errorf("转换后的 favicon.ico 超过 %d 字节，请使用更简单或更小的图标", maxFaviconSize)
}

func validateICO(data []byte) error {
	if len(data) < 22 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return errors.New("文件内容与 ICO 格式不匹配")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count == 0 || len(data) < 6+count*16 {
		return errors.New("ICO 文件目录无效")
	}
	for i := 0; i < count; i++ {
		entry := data[6+i*16 : 6+(i+1)*16]
		size := int(binary.LittleEndian.Uint32(entry[8:12]))
		offset := int(binary.LittleEndian.Uint32(entry[12:16]))
		if size <= 0 || offset < 6+count*16 || offset > len(data) || size > len(data)-offset {
			return errors.New("ICO 文件图像数据无效")
		}
	}
	return nil
}

type icoFrame struct {
	size int
	data []byte
}

func makeICO(frames []icoFrame) []byte {
	headerSize := 6 + len(frames)*16
	totalSize := headerSize
	for _, frame := range frames {
		totalSize += len(frame.data)
	}
	out := make([]byte, totalSize)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(len(frames)))

	offset := headerSize
	for i, frame := range frames {
		entry := 6 + i*16
		if frame.size < 256 {
			out[entry] = byte(frame.size)
			out[entry+1] = byte(frame.size)
		}
		binary.LittleEndian.PutUint16(out[entry+4:entry+6], 1)
		binary.LittleEndian.PutUint16(out[entry+6:entry+8], 32)
		binary.LittleEndian.PutUint32(out[entry+8:entry+12], uint32(len(frame.data)))
		binary.LittleEndian.PutUint32(out[entry+12:entry+16], uint32(offset))
		copy(out[offset:], frame.data)
		offset += len(frame.data)
	}
	return out
}
