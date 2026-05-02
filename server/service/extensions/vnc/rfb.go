package vnc

import (
	"bufio"
	"bytes"
	"crypto/des"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"sync"
	"time"

	"NanoKVM-Server/common"
	"NanoKVM-Server/service/hid"

	log "github.com/sirupsen/logrus"
)

const (
	rfbVersion       = "RFB 003.008\n"
	rfbSecurityVNC   = byte(2)
	rfbEncodingRaw   = int32(0)
	rfbServerName    = "NanoKVM VNC"
	authChallengeLen = 16
)

type rfbServer struct {
	cfg      config
	listener net.Listener
	done     chan struct{}
	mu       sync.Mutex
	conns    map[net.Conn]struct{}
}

type rfbClient struct {
	conn       net.Conn
	reader     *bufio.Reader
	writer     *bufio.Writer
	cfg        config
	hid        *hid.Hid
	keyboard   *vncKeyboard
	pixel      pixelFormat
	buttonMask byte
	lastFrame  time.Time
}

type pixelFormat struct {
	bitsPerPixel byte
	depth        byte
	bigEndian    bool
	trueColor    bool
	redMax       uint16
	greenMax     uint16
	blueMax      uint16
	redShift     byte
	greenShift   byte
	blueShift    byte
}

func newRFBServer(cfg config) *rfbServer {
	return &rfbServer{
		cfg:   cfg,
		done:  make(chan struct{}),
		conns: make(map[net.Conn]struct{}),
	}
}

func (s *rfbServer) Start() error {
	listener, err := net.Listen("tcp", s.cfg.Address)
	if err != nil {
		return err
	}

	s.listener = listener
	go s.acceptLoop()

	log.Debugf("VNC bridge listening on %s", s.cfg.Address)
	return nil
}

func (s *rfbServer) Stop() {
	select {
	case <-s.done:
	default:
		close(s.done)
	}

	if s.listener != nil {
		_ = s.listener.Close()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for conn := range s.conns {
		_ = conn.Close()
		delete(s.conns, conn)
	}
}

func (s *rfbServer) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.done:
				return
			default:
				log.Errorf("VNC accept failed: %s", err)
				return
			}
		}

		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()

		go func() {
			defer func() {
				_ = conn.Close()
				s.mu.Lock()
				delete(s.conns, conn)
				s.mu.Unlock()
			}()

			client := newRFBClient(conn, s.cfg)
			if err := client.Serve(); err != nil {
				log.Debugf("VNC client closed: %s", err)
			}
		}()
	}
}

func newRFBClient(conn net.Conn, cfg config) *rfbClient {
	device := hid.GetHid()
	device.Open()

	return &rfbClient{
		conn:     conn,
		reader:   bufio.NewReader(conn),
		writer:   bufio.NewWriter(conn),
		cfg:      cfg,
		hid:      device,
		keyboard: newVNCKeyboard(device),
		pixel:    defaultPixelFormat(),
	}
}

func (c *rfbClient) Serve() error {
	if err := c.handshake(); err != nil {
		return err
	}

	return c.readLoop()
}

func (c *rfbClient) handshake() error {
	if _, err := io.WriteString(c.writer, rfbVersion); err != nil {
		return err
	}
	if err := c.writer.Flush(); err != nil {
		return err
	}

	version := make([]byte, len(rfbVersion))
	if _, err := io.ReadFull(c.reader, version); err != nil {
		return err
	}

	if err := c.writer.WriteByte(1); err != nil {
		return err
	}
	if err := c.writer.WriteByte(rfbSecurityVNC); err != nil {
		return err
	}
	if err := c.writer.Flush(); err != nil {
		return err
	}

	selected, err := c.reader.ReadByte()
	if err != nil {
		return err
	}
	if selected != rfbSecurityVNC {
		return fmt.Errorf("unsupported VNC security type %d", selected)
	}

	challenge := make([]byte, authChallengeLen)
	if _, err := rand.Read(challenge); err != nil {
		return err
	}
	if _, err := c.writer.Write(challenge); err != nil {
		return err
	}
	if err := c.writer.Flush(); err != nil {
		return err
	}

	response := make([]byte, authChallengeLen)
	if _, err := io.ReadFull(c.reader, response); err != nil {
		return err
	}
	if !verifyVNCPassword(c.cfg.Password, challenge, response) {
		if err := binary.Write(c.writer, binary.BigEndian, uint32(1)); err != nil {
			return err
		}
		reason := []byte("authentication failed")
		if err := binary.Write(c.writer, binary.BigEndian, uint32(len(reason))); err != nil {
			return err
		}
		if _, err := c.writer.Write(reason); err != nil {
			return err
		}
		_ = c.writer.Flush()
		return fmt.Errorf("authentication failed")
	}

	if err := binary.Write(c.writer, binary.BigEndian, uint32(0)); err != nil {
		return err
	}
	if err := c.writer.Flush(); err != nil {
		return err
	}

	if _, err := c.reader.ReadByte(); err != nil {
		return err
	}

	return c.writeServerInit()
}

func (c *rfbClient) writeServerInit() error {
	if err := binary.Write(c.writer, binary.BigEndian, c.cfg.Width); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, c.cfg.Height); err != nil {
		return err
	}

	if _, err := c.writer.Write(c.pixel.Bytes()); err != nil {
		return err
	}

	name := []byte(rfbServerName)
	if err := binary.Write(c.writer, binary.BigEndian, uint32(len(name))); err != nil {
		return err
	}
	if _, err := c.writer.Write(name); err != nil {
		return err
	}

	return c.writer.Flush()
}

func (c *rfbClient) readLoop() error {
	for {
		messageType, err := c.reader.ReadByte()
		if err != nil {
			return err
		}

		switch messageType {
		case 0:
			if err := c.readSetPixelFormat(); err != nil {
				return err
			}
		case 2:
			if err := c.readSetEncodings(); err != nil {
				return err
			}
		case 3:
			if err := c.readFramebufferUpdateRequest(); err != nil {
				return err
			}
		case 4:
			if err := c.readKeyEvent(); err != nil {
				return err
			}
		case 5:
			if err := c.readPointerEvent(); err != nil {
				return err
			}
		case 6:
			if err := c.readClientCutText(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported VNC message type %d", messageType)
		}
	}
}

func (c *rfbClient) readSetPixelFormat() error {
	if err := c.skip(3); err != nil {
		return err
	}

	raw := make([]byte, 16)
	if _, err := io.ReadFull(c.reader, raw); err != nil {
		return err
	}

	format := pixelFormat{
		bitsPerPixel: raw[0],
		depth:        raw[1],
		bigEndian:    raw[2] != 0,
		trueColor:    raw[3] != 0,
		redMax:       binary.BigEndian.Uint16(raw[4:6]),
		greenMax:     binary.BigEndian.Uint16(raw[6:8]),
		blueMax:      binary.BigEndian.Uint16(raw[8:10]),
		redShift:     raw[10],
		greenShift:   raw[11],
		blueShift:    raw[12],
	}

	if format.Supported() {
		c.pixel = format
	}

	return nil
}

func (c *rfbClient) readSetEncodings() error {
	if err := c.skip(1); err != nil {
		return err
	}

	count, err := c.readUint16()
	if err != nil {
		return err
	}

	return c.skip(int(count) * 4)
}

func (c *rfbClient) readFramebufferUpdateRequest() error {
	if err := c.skip(1); err != nil {
		return err
	}
	if err := c.skip(8); err != nil {
		return err
	}

	minInterval := time.Second / time.Duration(c.cfg.FPS)
	if since := time.Since(c.lastFrame); since < minInterval {
		time.Sleep(minInterval - since)
	}
	c.lastFrame = time.Now()

	return c.writeFrame()
}

func (c *rfbClient) readKeyEvent() error {
	down, err := c.reader.ReadByte()
	if err != nil {
		return err
	}
	if err := c.skip(2); err != nil {
		return err
	}

	keysym, err := c.readUint32()
	if err != nil {
		return err
	}

	c.keyboard.Handle(keysym, down != 0)
	return nil
}

func (c *rfbClient) readPointerEvent() error {
	mask, err := c.reader.ReadByte()
	if err != nil {
		return err
	}

	x, err := c.readUint16()
	if err != nil {
		return err
	}
	y, err := c.readUint16()
	if err != nil {
		return err
	}

	c.writePointerReport(mask, x, y)
	c.buttonMask = mask & 0x07
	return nil
}

func (c *rfbClient) readClientCutText() error {
	if err := c.skip(3); err != nil {
		return err
	}

	length, err := c.readUint32()
	if err != nil {
		return err
	}

	return c.skip(int(length))
}

func (c *rfbClient) writeFrame() error {
	raw, err := c.captureRawFrame()
	if err != nil {
		log.Debugf("VNC frame capture failed: %s", err)
		raw = make([]byte, int(c.cfg.Width)*int(c.cfg.Height)*c.pixel.BytesPerPixel())
	}

	header := []byte{0, 0, 0, 1}
	if _, err := c.writer.Write(header); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, uint16(0)); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, uint16(0)); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, c.cfg.Width); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, c.cfg.Height); err != nil {
		return err
	}
	if err := binary.Write(c.writer, binary.BigEndian, rfbEncodingRaw); err != nil {
		return err
	}
	if _, err := c.writer.Write(raw); err != nil {
		return err
	}

	return c.writer.Flush()
}

func (c *rfbClient) captureRawFrame() ([]byte, error) {
	data, result := common.GetKvmVision().ReadMjpeg(c.cfg.Width, c.cfg.Height, c.cfg.Quality)
	if result < 0 || len(data) == 0 {
		return nil, fmt.Errorf("kvm image read failed: %d", result)
	}

	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	return imageToRFBRaw(img, c.cfg.Width, c.cfg.Height, c.pixel), nil
}

func imageToRFBRaw(img image.Image, width uint16, height uint16, format pixelFormat) []byte {
	bounds := img.Bounds()
	bytesPerPixel := format.BytesPerPixel()
	dst := make([]byte, int(width)*int(height)*bytesPerPixel)
	i := 0

	for y := 0; y < int(height); y++ {
		sourceY := bounds.Min.Y + y*bounds.Dy()/int(height)
		for x := 0; x < int(width); x++ {
			sourceX := bounds.Min.X + x*bounds.Dx()/int(width)
			r, g, b, _ := img.At(sourceX, sourceY).RGBA()
			i += format.Encode(dst[i:], byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}

	return dst
}

func (c *rfbClient) writePointerReport(mask byte, x uint16, y uint16) {
	buttons := byte(0)
	if mask&0x01 != 0 {
		buttons |= 0x01
	}
	if mask&0x02 != 0 {
		buttons |= 0x04
	}
	if mask&0x04 != 0 {
		buttons |= 0x02
	}

	wheel := byte(0)
	if mask&0x08 != 0 {
		wheel = 1
	}
	if mask&0x10 != 0 {
		wheel = 0xff
	}

	hidX := normalizePointer(x, c.cfg.Width)
	hidY := normalizePointer(y, c.cfg.Height)
	report := []byte{
		buttons,
		byte(hidX & 0xff),
		byte((hidX >> 8) & 0xff),
		byte(hidY & 0xff),
		byte((hidY >> 8) & 0xff),
		wheel,
	}

	c.hid.WriteHid2(report)
}

func normalizePointer(value uint16, size uint16) uint16 {
	if size <= 1 {
		return 1
	}
	if value >= size {
		value = size - 1
	}

	normalized := uint32(value)*0x7fff/uint32(size-1) + 1
	if normalized > 0x7fff {
		normalized = 0x7fff
	}
	return uint16(normalized)
}

func verifyVNCPassword(password string, challenge []byte, response []byte) bool {
	key := make([]byte, 8)
	copy(key, []byte(password))
	for i := range key {
		key[i] = reverseBits(key[i])
	}

	block, err := des.NewCipher(key)
	if err != nil {
		return false
	}

	expected := make([]byte, authChallengeLen)
	block.Encrypt(expected[:8], challenge[:8])
	block.Encrypt(expected[8:], challenge[8:])

	return subtle.ConstantTimeCompare(expected, response) == 1
}

func reverseBits(value byte) byte {
	value = (value&0xf0)>>4 | (value&0x0f)<<4
	value = (value&0xcc)>>2 | (value&0x33)<<2
	value = (value&0xaa)>>1 | (value&0x55)<<1
	return value
}

func defaultPixelFormat() pixelFormat {
	return pixelFormat{
		bitsPerPixel: 32,
		depth:        24,
		trueColor:    true,
		redMax:       255,
		greenMax:     255,
		blueMax:      255,
		redShift:     16,
		greenShift:   8,
		blueShift:    0,
	}
}

func (p pixelFormat) Bytes() []byte {
	raw := make([]byte, 16)
	raw[0] = p.bitsPerPixel
	raw[1] = p.depth
	if p.bigEndian {
		raw[2] = 1
	}
	if p.trueColor {
		raw[3] = 1
	}
	binary.BigEndian.PutUint16(raw[4:6], p.redMax)
	binary.BigEndian.PutUint16(raw[6:8], p.greenMax)
	binary.BigEndian.PutUint16(raw[8:10], p.blueMax)
	raw[10] = p.redShift
	raw[11] = p.greenShift
	raw[12] = p.blueShift
	return raw
}

func (p pixelFormat) Supported() bool {
	if !p.trueColor {
		return false
	}
	switch p.bitsPerPixel {
	case 8, 16, 32:
		return p.BytesPerPixel() > 0
	default:
		return false
	}
}

func (p pixelFormat) BytesPerPixel() int {
	if p.bitsPerPixel%8 != 0 {
		return 0
	}
	return int(p.bitsPerPixel / 8)
}

func (p pixelFormat) Encode(dst []byte, r byte, g byte, b byte) int {
	value := p.channelValue(r, p.redMax, p.redShift) |
		p.channelValue(g, p.greenMax, p.greenShift) |
		p.channelValue(b, p.blueMax, p.blueShift)

	bytesPerPixel := p.BytesPerPixel()
	if p.bigEndian {
		for i := 0; i < bytesPerPixel; i++ {
			shift := uint((bytesPerPixel - i - 1) * 8)
			dst[i] = byte(value >> shift)
		}
		return bytesPerPixel
	}

	for i := 0; i < bytesPerPixel; i++ {
		dst[i] = byte(value >> uint(i*8))
	}
	return bytesPerPixel
}

func (p pixelFormat) channelValue(channel byte, max uint16, shift byte) uint32 {
	if max == 0 {
		return 0
	}
	scaled := uint32(channel) * uint32(max) / 255
	return scaled << shift
}

func (c *rfbClient) skip(count int) error {
	if count <= 0 {
		return nil
	}
	_, err := io.CopyN(io.Discard, c.reader, int64(count))
	return err
}

func (c *rfbClient) readUint16() (uint16, error) {
	var value uint16
	err := binary.Read(c.reader, binary.BigEndian, &value)
	return value, err
}

func (c *rfbClient) readUint32() (uint32, error) {
	var value uint32
	err := binary.Read(c.reader, binary.BigEndian, &value)
	return value, err
}
