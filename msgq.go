package gomsgq

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"github.com/edsrzf/mmap-go"
)

var OPENPILOT_PREFIX = os.Getenv("OPENPILOT_PREFIX")
var USE_MSGQ_PREFIX = os.Getenv("USE_MSGQ_PREFIX")
const PATH_PREFIX = "/dev/shm/"
const ALT_PATH_PREFIX = "/tmp/"
const MSGQ_PREFIX = "msgq_"
const DEFAULT_MAX_READERS = 15

func (m *Msgq) HeaderSize() int64 {
	return (3 * 8 + 3 * m.MaxReaders * 8) + align(3 * 8 + 3 * m.MaxReaders * 8)
}

type Msgq struct {
  Size int64
  Path string
  File *os.File
	MaxReaders int64
  Mem mmap.MMap
	Data []uint8
  Header Header
}

func (m *Msgq) WraparoundPosition() uint64 {
	position := uint64(0)
	for position + 8 < uint64(len(m.Data)) {
		size := *(*int64) (unsafe.Pointer(&m.Data[position]))
		if size == -1 {
			break
		}
		position += 8 + uint64(size) + uint64(align(size))

	}
	return position
}

func pathPrefix() string {
	if _, err := os.Stat(PATH_PREFIX); err == nil {
		return PATH_PREFIX
	}
	return ALT_PATH_PREFIX
}

func IsPrefixedMsgq() bool {
	if USE_MSGQ_PREFIX != "" {
		return USE_MSGQ_PREFIX == "true"
	}

	entries, err := os.ReadDir(pathPrefix())
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), MSGQ_PREFIX) && entry.Type().IsRegular() {
			return true
		}
	}
	return false
}

func align(length int64) int64 {
	remainder := length % 8
	if remainder == 0 {
		return 0
	}
	return 8 - remainder
}

func (m *Msgq) Close() (error, error) {
  var memErr error = nil
  var fileErr error = nil
  if m.Mem != nil {
    memErr = m.Mem.Unmap()
  }
  if m.File != nil {
    fileErr = m.File.Close()
  }
  return memErr, fileErr
}

func (m *Msgq) Init(path string, size int64, maxReaders int64) error {
  if(size >= 0xFFFFFFFF) {
    return errors.New("buffer must be smaller than 2^32 bytes")
  }
  m.Path = path
  m.Size = size
	m.MaxReaders = maxReaders
	if m.MaxReaders <= 0 {
		m.MaxReaders = DEFAULT_MAX_READERS
	}

	fullPath := pathPrefix()

	if IsPrefixedMsgq() {
		fullPath = fullPath + MSGQ_PREFIX
	}
  if OPENPILOT_PREFIX != "" {
    fullPath = fullPath + OPENPILOT_PREFIX + "/"
  }
  fullPath = fullPath + path
  f, err := os.OpenFile(fullPath, os.O_RDWR | os.O_CREATE, 0664)
  if err != nil {
    return err
  }
  err = f.Truncate(size + int64(m.HeaderSize()))
  if err != nil {
    return err
  }
  err = f.Sync()
  if err != nil {
    return err
  }
  mem, err := mmap.Map(f, mmap.RDWR, 0)
  if err != nil {
    return err
  }
  m.Mem = mem
  m.Header = Header{}
  m.Header.Init(mem, m.MaxReaders)
  data := unsafe.Slice((*byte)(unsafe.Pointer(&mem[m.HeaderSize()])), size)
	m.Data = data

  return nil
}

func (m *Msgq) WaitForSubscriber() {
	for *m.Header.NumReaders == 0 {
		err := m.Mem.Flush()
		if err != nil {
			panic("Msgq failed to flush")
		}
	}
}

