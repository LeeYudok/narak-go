package ppt

import "io"

// bytesReaderAt 는 []byte 를 io.ReaderAt 로 감싸는 어댑터다.
// CFB 스트림을 통째로 메모리에 올린 뒤 랜덤 접근하는 데 쓴다.
type bytesReaderAt struct {
	b []byte
}

// ReadAt 은 데이터 p를 오프셋 off 부터 읽어 채운다.
func (r *bytesReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, io.EOF
	}
	if off >= int64(len(r.b)) {
		return 0, io.EOF
	}
	n := copy(p, r.b[off:])
	if n < len(p) {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}
