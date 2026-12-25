package archive

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestSevenReal(t *testing.T) {
	t.Setenv("PATH", "")
	for _, method := range []string{"lzma1", "lzma2", "deflate", "bzip2"} {
		t.Run(method, func(t *testing.T) {
			path := fixture(t, method)
			dest := t.TempDir()
			files, err := Extract(path, dest, 256008)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 4 {
				t.Fatal(files)
			}
			want := make([]byte, 256000)
			for i := range want {
				want[i] = byte(i)
			}
			for name, data := range map[string][]byte{"a": []byte("foo\n"), "b": []byte("bar\n"), "empty": {}, "sub/한글": want} {
				got, err := os.ReadFile(filepath.Join(dest, name))
				if err != nil || !bytes.Equal(got, data) {
					t.Fatalf("%s: %v len %d", name, err, len(got))
				}
			}
			if _, err = Extract(path, t.TempDir(), 256007); err == nil {
				t.Fatal("limit ignored")
			}
		})
	}
}

// Synthetic libarchive samples. The compressed cases contain a, b, empty,
// and sub/한글 (bytes 0..255 repeated 1000 times). The stored case contains a.
var samples = map[string]string{
	"lzma1": `N3q8ryccAAMGuhkIBQIAAAAAAAAjAAAAAAAAAOSBDLYAMxvsFGNhvWfj8ORtb9suL658LHWGXvpf12wcEuBLce2bqmKVrEMn
hjfR4kqeS/pVhnka/p+DsfvVFoy+5i1VfDHwSbwgBP5NDbTZaxIRQSR6cI8x16jNja8KRBUhtg1DUewSwi9GH7A9L/BntdG4
SVenPtA/96Dv+VeQhvBRHpTjVxP9HePoYJpBPZm36qfhIjDiXzW4utJPR3UBokV1Om25FgYd1gIKFhks/sqv6eXgJ2TTgyK2
FKgshRvbQ4Iwg70ggs4ttUHfwVz/61mhli1CyANX+y9fke43QfICg8uZAfNk3DlxOMSTAafStwaE9I0J1CcRm5Kpk92uGyjx
iqKuq/eOv+/AlpsYS8z8JSf27bNY8V5f5BkoBTFeZ6AIVtU92wnJ9+eeSWW0N15ndg+sk+2L1haTuIvfNq8zVFSybVHht2IT
4wSJhw7/EJP4cXhZ9YYY6jEf//6fcGAAAIEzB64P1TnsvNck0/6zfi+Jkr6+PeoLvb9e6SLl7+rFEQ1XD/72w3QZeeKdfUcW
2kITZvvu3NSY86YIp11ZUYnDR6GU7R/axe1g6yZSVTmB9EUbLB46V0lVMKWhnI8W0BOa6eUU9WpgqfEW2r1nfBAz5WbH4X0i
aduRc1iqoOdKit5B0j4G0ffIXp0hGsmDorNuinOXz9vObfFckRp8dv/+QSQAFwaBXwEJgKYABwsBAAEjAwEBBV0AAIAADIEG
CgG+ZJk6AAA=`,
	"lzma2": `N3q8ryccAANsmV7nBgIAAAAAAAAdAAAAAAAAACaSO/Xj6AcBWV0AMxvsFGNhvWfj8ORtb9suL658LHWGXvpf12wcEuBLce2b
qmKVrEMnhjfR4kqeS/pVhnka/p+DsfvVFoy+5i1VfDHwSbwgBP5NDbTZaxIRQSR6cI8x16jNja8KRBUhtg1DUewSwi9GH7A9
L/BntdG4SVenPtA/96Dv+VeQhvBRHpTjVxP9HePoYJpBPZm36qfhIjDiXzW4utJPR3UBokV1Om25FgYd1gIKFhks/sqv6eXg
J2TTgyK2FKgshRvbQ4Iwg70ggs4ttUHfwVz/61mhli1CyANX+y9fke43QfICg8uZAfNk3DlxOMSTAafStwaE9I0J1CcRm5Kp
k92uGyjxiqKuq/eOv+/AlpsYS8z8JSf27bNY8V5f5BkoBTFeZ6AIVtU92wnJ9+eeSWW0N15ndg+sk+2L1haTuIvfNq8zVFSy
bVHht2IT4wSJhw7/EJP4cXhZ9YYXkAAAAOAA/wCdXQAAgTMHrg/VOfgVVyTT/rNwFrF92OJCndOn+10wLiKLkRfA7Ak6AWSh
9TE5MZr1F7c/v7tkV8j+RlXBaJwWvjqMYLmx6HwICWMS6NLDSrIeP6NKOUldRp2w8MWR3ZMqZZc2K80YfA5hJTCE0RlejibF
w394ZhFtlGbZGRCTWVEbQWc1D8vGNe9j6/eeQHGdFHsJr7spYMvSLKp4AAAAABcGgWEBCYClAAcLAQABISEBFgyBAAoBQ6/8
RgAA`,
	"small": `N3q8ryccAAOxFpFRBAAAAAAAAABSAAAAAAAAADYW1mtmb28KAQQGAAEJBAAHCwEAAQEADAQACAoBqGUyfgAABQERBQBhAAAA
FAoBAFdpAn98lN0BEgoBAFdpAn98lN0BEwoBAPA/B398lN0BFQYBACCApIEAAA==`,
	"bzip2": `N3q8ryccAANEBZ0yqwQAAAAAAAAjAAAAAAAAAK9smctCWmg2MUFZJlNZZAuR1QDJLn//////////////////////////////
///////////////gBp4AAAAAAAAJMABMAATAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABJgAJgACYAAAAAAAAAAAAAAA
AAAAAAAAAAAAAAAAAAAAAAJMABMAATAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABJgAJgACYAAAAAAAAAAAAAAAAAAAA
AAAAAAAAAAAAAAAAACaqqqephoAAATAAAAARgAAA0AA0ADTQATTEwAAARgAAAAAAAAAAAAAAmBMSYACYAAmAAAAAAAAAAAAA
AAAAAAAAAAAAAAAAAAAAAAAAGI/wKDAVIP61IMMqQYbUgw6pBh9SDA1IMQqQYjUgwuJ1IMJilSDFakGLVIMXqQYxUgxmpBjV
SDG6kGOVIMdqQY9Ugx+pBkFSDIakGRVIMjqQZJUg/tUgyWpBk1SDJ6kGUVIMpqQZVUgyupBllSDLakGXVIMvqQZhUgzGpBmV
SDM6kGaVIM1qQZtUgzepBnFSDOakGdVIM7qQZ5Ugz2pBn1SDP6kGgVINBqQaFUg0OpB/epB/ipBolSDRakGjVINHqQaRUg0m
pBpVSDS6kGmVINNqQadUg0+pBqFSDUakGpVINTqQapUg1WpBq1SDV6kGsVINZqQa1UgwVSDW6kGuVINdqQa9Ug1+pBsFSDYa
kGxVINjqQbJUg2WpBs1SDB4LB1IMBUg2ipBtNSDaqkG1bXUg2ypBttSDbqkG31INwqQbjUg3KpBg8DhKkGAqQbnUgxfC1INs
qQbpUg3WpBu1SDd6kG8VIN5qQb1Ug3upBvlSDfakH+akG/VIP9VIN/qQcBUg4GpB/upBwVSDg6kHCVIOFqQcNUg4epBxFSDi
akHFVIOLqQcZUg42pBx1SDj6kHIVIORqQclUg5OpBylSDlakHLVIOXqQcxUg/5Ug/7Ug5mpBzVSDm6kHOVIOdqQc9Ug5+pB0
FSDoakHRVIOjqQdJUg6WpB01SDp6kHUVIOpqQdVUg6upB1lSDrakHXVIOvqQdhUg7GpB2VSDs6kHaVIO1qQdtUg7epB3FSDu
akHdVIO7qQd5Ug72pB31SDv6kHgVIPBqQeFUg8OpB4lSDxakHjVIPHqQeRUg8mpB5VSDy6kHmVIPNqQedUg8+pB6FSD0akHp
VIPTqQepUg9WpB61SD16kHsVIPZqQe1Ug9upB7lSD3akHvVIPfqQfBUg+GpB8VSD46kHyVIPlqQfNUg+epB9FSD6akH1VIPr
qQfZUg+2pB91SD76kH4VIPxqQf+qQflUg/OpB+lSD9akH7VIP3qQf/qQfxUg/kXckU4UJBkC5HVAAACBMweuD9VZBl95xmba
i4jvgTyAJO89syxAlkFAzgc76+t8hfeB76/FrJWATTnmql6QOjwFYbBYolX5nOxMT73n2jbHF7Jc1zXCsIZVfw2f+TTM7BvW
R/ZmZBcIm26IIxo2bomLWpaEuurLEL8W3mKgqI75BTB32cgoZ6KlgKpD5po3MLmtmjD8RpxRRUyOOSLi+1/+Y+lg02Q343/9
JfAAFwaECQEJgKIABwsBAAEjAwEBBV0AAIAADIEACgGrMQX7AAA=`,
	"deflate": `N3q8ryccAAO3lUx33AUAAAAAAAAjAAAAAAAAAF1rYpftz2ODEAYAANDcdnFr2bVs27Zby3fV5a4u29yy7baw1WrZtm3bNn5E
X9/7By84JCQgKDA0IEzYcOEjRIwU+YcfA6JEjRY9Rsyffo71S+w4cePFT5AwUeIkSZMlT5Hy11Sp06RNlz5DxkyZs2TNlj1H
zly58+TNl79AwUKFixQtVrxEyVKly5QtV75CxUqVq1StVr1GzVq1f6vze9169Rs0bNQ4MKhJ02bBzVu0bNW6Tdt2Ie07hHbs
1LlL127de/Ts1btP3379BwwcNHjI0GHDR/zx58hRo8eMHTd+wsRJk6dMnTZ9xsxZs+fMnTd/wcJFf/29eMnSZf/8u3zFfytX
/b96zdp16zds3LR5y9Zt23fs3LV7z959+w8cPHT4yNFjx0+cPHX6zNlz5y9cvHT5ytVr12/cvHX7zt179x88fPT4ydNnz1+8
fPX6zdt37z98/PT5y1d/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/
f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f39/f3//7/9/
AwAAgTMHrg/VZRcrVyTT/rKXesET6ljongYFuy9OUi200cqv+eBbIUlPH3FJ65p9+YUYHlRPXHfRLxLGaNjhyrD2hMEJEEAq
7D5kTPbryKyb3VpFUc8akckW7bMEl4fypBoBZdLhHDM7w5n1dGAGQPfQBql4qC5B+6WYmDp0OzwahZSZizPFFuxh4jynCFT7
HRKmgOkOrgCUcDTwkB8f/xfkAAAXBoU5AQmAowAHCwEAASMDAQEFXQAAgAAMgQAKAVj85e0AAA==`,
}

func fixture(t *testing.T, method string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(samples[method])
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.7z")
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSevenIntegrity(t *testing.T) {
	path := fixture(t, "small")
	dest := t.TempDir()
	if _, err := Extract(path, dest, 4); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "a")); err != nil || string(b) != "foo\n" {
		t.Fatal("stored data", err)
	}
	if _, err := Extract(path, dest, 4); err == nil {
		t.Fatal("overwrote existing file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{8, 32, len(b) - 1} {
		b[i] ^= 1
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = Extract(path, t.TempDir(), 4); err == nil {
			t.Fatalf("corruption at %d accepted", i)
		}
		b[i] ^= 1
	}
}
func TestSevenUnsafeName(t *testing.T) {
	for _, name := range []string{"../x", "/x", "..\\x", "C:/x", "."} {
		b := []byte{1, 17, byte(3 + 2*len(name)), 0}
		for i := range len(name) {
			b = append(b, name[i], 0)
		}
		b = append(b, 0, 0, 0, 0)
		r := sevenReader{b: b}
		if _, err := r.entries(); err == nil {
			t.Fatal(name)
		}
	}
}
func TestLZMA2Raw(t *testing.T) {
	src := []byte{1, 0, 1, 'a', 'b', 2, 0, 0, 'c', 0}
	got, err := decodeLZ(src, []byte{16}, 3, true)
	if err != nil || string(got) != "abc" {
		t.Fatal(got, err)
	}
	for i := range len(src) {
		if _, err := decodeLZ(src[:i], []byte{16}, 3, true); err == nil {
			t.Fatal(i)
		}
	}
}
