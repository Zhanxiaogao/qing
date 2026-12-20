package certmgr

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"testing"
)

type plistDict struct {
	Entries map[string]plistValue
}

type plistValue struct {
	Kind string // string | integer | data | bool | array | dict
	Text string
	Arr  []plistDict
}

func parsePlistDict(t *testing.T, dec *xml.Decoder) plistDict {
	t.Helper()
	d := plistDict{Entries: make(map[string]plistValue)}
	var curKey string
	for {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("parse plist dict: %v", err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "key":
				var k string
				if err := dec.DecodeElement(&k, &el); err != nil {
					t.Fatalf("decode key: %v", err)
				}
				curKey = k
			case "string", "integer", "data":
				var s string
				if err := dec.DecodeElement(&s, &el); err != nil {
					t.Fatalf("decode %s: %v", el.Name.Local, err)
				}
				d.Entries[curKey] = plistValue{Kind: el.Name.Local, Text: s}
			case "true", "false":
				if err := dec.Skip(); err != nil {
					t.Fatalf("skip bool: %v", err)
				}
				d.Entries[curKey] = plistValue{Kind: "bool", Text: el.Name.Local}
			case "array":
				var arr []plistDict
				for {
					nt, err := dec.Token()
					if err != nil {
						t.Fatalf("parse array: %v", err)
					}
					if se, ok := nt.(xml.StartElement); ok && se.Name.Local == "dict" {
						arr = append(arr, parsePlistDict(t, dec))
					} else if ee, ok := nt.(xml.EndElement); ok && ee.Name.Local == "array" {
						break
					}
				}
				d.Entries[curKey] = plistValue{Kind: "array", Arr: arr}
			default:
				if err := dec.Skip(); err != nil {
					t.Fatalf("skip %s: %v", el.Name.Local, err)
				}
			}
		case xml.EndElement:
			if el.Name.Local == "dict" {
				return d
			}
		}
	}
}

func parseMobileConfig(t *testing.T, data []byte) plistDict {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("xml error: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "dict" {
			return parsePlistDict(t, dec)
		}
	}
	t.Fatal("missing root <dict> in mobileconfig")
	return plistDict{}
}

var uuidRe = regexp.MustCompile(`^[0-9A-F]{8}-[0-9A-F]{4}-4[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}$`)

func TestBuildMobileConfig_StructureAndPublicOnly(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mc, err := mgr.CAMobileConfigBytes()
	if err != nil {
		t.Fatalf("CAMobileConfigBytes: %v", err)
	}
	if strings.Contains(string(mc), "PRIVATE KEY") {
		t.Fatal("mobileconfig must never contain private key material")
	}

	root := parseMobileConfig(t, mc)
	if got := root.Entries["PayloadType"].Text; got != "Configuration" {
		t.Fatalf("root PayloadType = %q, want Configuration", got)
	}
	if got := root.Entries["PayloadVersion"].Text; got != "1" {
		t.Fatalf("root PayloadVersion = %q, want 1", got)
	}
	if got := root.Entries["PayloadRemovalDisallowed"].Text; got != "false" {
		t.Fatalf("PayloadRemovalDisallowed = %q, want false", got)
	}
	rootUUID := root.Entries["PayloadUUID"].Text
	if !uuidRe.MatchString(rootUUID) {
		t.Fatalf("invalid root PayloadUUID: %q", rootUUID)
	}
	if !strings.HasPrefix(root.Entries["PayloadIdentifier"].Text, "local.qing.rootca.") {
		t.Fatalf("unexpected PayloadIdentifier: %q", root.Entries["PayloadIdentifier"].Text)
	}

	items := root.Entries["PayloadContent"].Arr
	if len(items) != 1 {
		t.Fatalf("PayloadContent len = %d, want 1", len(items))
	}
	item := items[0]
	if got := item.Entries["PayloadType"].Text; got != "com.apple.security.root" {
		t.Fatalf("inner PayloadType = %q, want com.apple.security.root", got)
	}
	innerUUID := item.Entries["PayloadUUID"].Text
	if !uuidRe.MatchString(innerUUID) || innerUUID == rootUUID {
		t.Fatalf("invalid or duplicate inner PayloadUUID: %q (root=%q)", innerUUID, rootUUID)
	}
	cleanB64 := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			return -1
		}
		return r
	}, item.Entries["PayloadContent"].Text)
	decodedDER, err := base64.StdEncoding.DecodeString(cleanB64)
	if err != nil {
		t.Fatalf("decode PayloadContent base64: %v", err)
	}
	if !bytes.Equal(decodedDER, mgr.CADERBytes()) {
		t.Fatal("decoded mobileconfig DER does not match CADERBytes")
	}
}

func TestBuildMobileConfig_DeterministicAndChangesOnRegenerate(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	first, err := mgr.CAMobileConfigBytes()
	if err != nil {
		t.Fatalf("first CAMobileConfigBytes: %v", err)
	}
	second, err := mgr.CAMobileConfigBytes()
	if err != nil {
		t.Fatalf("second CAMobileConfigBytes: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("expected deterministic mobileconfig output for same CA")
	}
	root1 := parseMobileConfig(t, first)

	if err := mgr.RegenerateCA(); err != nil {
		t.Fatalf("RegenerateCA: %v", err)
	}
	third, err := mgr.CAMobileConfigBytes()
	if err != nil {
		t.Fatalf("third CAMobileConfigBytes: %v", err)
	}
	root2 := parseMobileConfig(t, third)
	if root1.Entries["PayloadIdentifier"].Text == root2.Entries["PayloadIdentifier"].Text {
		t.Fatal("PayloadIdentifier should change after RegenerateCA")
	}
	if root1.Entries["PayloadUUID"].Text == root2.Entries["PayloadUUID"].Text {
		t.Fatal("PayloadUUID should change after RegenerateCA")
	}
}

func TestBuildMobileConfig_RejectsInvalidAndEscapesName(t *testing.T) {
	if _, err := BuildMobileConfig(nil, ""); err == nil {
		t.Fatal("expected error for empty DER")
	}
	if _, err := BuildMobileConfig([]byte("not-a-cert"), ""); err == nil {
		t.Fatal("expected error for invalid DER")
	}
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	special := `qing <CA> & "Test" 'Root'`
	mc, err := BuildMobileConfig(mgr.CADERBytes(), special)
	if err != nil {
		t.Fatalf("BuildMobileConfig with special name: %v", err)
	}
	root := parseMobileConfig(t, mc)
	if got := root.Entries["PayloadDisplayName"].Text; got != special {
		t.Fatalf("PayloadDisplayName = %q, want %q", got, special)
	}
}
