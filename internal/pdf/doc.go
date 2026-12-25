// Package pdf 는 순수 Go 표준 라이브러리만으로 PDF(.pdf) 텍스트/표를 마크다운으로
// 추출한다. 외부 C++/PDFium 의존이 없다. FlateDecode 는 표준 compress/zlib 로,
// ASCIIHex/ASCII85 는 직접 구현한 디코더로 처리한다.
package pdf
