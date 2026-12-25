// package hwp reads HWP 5.0 documents (한글 워드프로세서, the .hwp binary
// format used by every Korean public institution) as a tree of typed records.
//
// It exposes the layer that existing Go HWP tools keep private: the record
// stream itself (tag, level, size, with the 0xFFF extended-size escape),
// assembled into a tree by level, plus typed decoders for the records that
// carry text and table topology — paragraph headers, paragraph text with
// its control characters, character-shape runs, control headers, tables and
// cells. Everything else is returned as a raw Record for the caller to decode.
//
// 배포용 (distribution) documents are decrypted (AES-128, spec 3.2.11).
// Not implemented: password-encrypted documents are detected and refused,
// and DocInfo records are returned raw.
//
// 본 제품은 한글과컴퓨터의 한글 문서 파일(.hwp) 공개 문서를 참고하여 개발하였습니다.
// (This package was developed with reference to Hancom's published HWP
// document file format specification, as its licence requires us to state.)
package hwp
