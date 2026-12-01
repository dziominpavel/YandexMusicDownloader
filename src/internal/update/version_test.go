package update

import (
	"errors"
	"testing"
)

func TestVersionParse(t *testing.T) {
	cases := []struct {
		in      string
		major   int
		minor   int
		patch   int
		wantErr bool
	}{
		{in: "1.2.0", major: 1, minor: 2},
		{in: "v1.10.0", major: 1, minor: 10},
		{in: "0.0.1", patch: 1},
		{in: "1.2", wantErr: true},
		{in: "1.2.3.4", wantErr: true},
		{in: "1.2.3-beta", wantErr: true},
		{in: "vv1.2.0", wantErr: true},
		{in: "V1.2.0", wantErr: true},
		{in: "", wantErr: true},
		{in: " 1.2.0", major: 1, minor: 2},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			if tc.wantErr {
				if !errors.Is(err, ErrBadVersion) {
					t.Fatalf("Parse(%q) err = %v, want ErrBadVersion", tc.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) err = %v", tc.in, err)
			}
			if got.Major != tc.major || got.Minor != tc.minor || got.Patch != tc.patch {
				t.Fatalf("Parse(%q) = %+v, want %d.%d.%d", tc.in, got, tc.major, tc.minor, tc.patch)
			}
		})
	}
}

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		left, right string
		newer       bool
	}{
		{left: "1.10.0", right: "1.9.0", newer: true},
		{left: "1.9.0", right: "1.10.0", newer: false},
		{left: "1.2.0", right: "v1.1.0", newer: true},
		{left: "1.1.1", right: "1.1.0", newer: true},
		{left: "1.1.0", right: "1.1.0", newer: false},
		{left: "v1.1.0", right: "1.2.0", newer: false},
	}
	for _, tc := range cases {
		t.Run(tc.left+" vs "+tc.right, func(t *testing.T) {
			left, err := Parse(tc.left)
			if err != nil {
				t.Fatal(err)
			}
			right, err := Parse(tc.right)
			if err != nil {
				t.Fatal(err)
			}
			if got := left.NewerThan(right); got != tc.newer {
				t.Fatalf("%s newer than %s = %v, want %v", tc.left, tc.right, got, tc.newer)
			}
		})
	}
}

func TestVersionString(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "1.2.0", want: "1.2.0"},
		{in: "v1.10.3", want: "1.10.3"},
		{in: "0.0.1", want: "0.0.1"},
	}
	for _, tc := range cases {
		v, err := Parse(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.String(); got != tc.want {
			t.Fatalf("Version.String() = %q, want %q", got, tc.want)
		}
	}
}

func TestVersionEmbedded(t *testing.T) {
	for _, in := range []string{"", "   "} {
		_, err := Embedded(in)
		if !errors.Is(err, ErrNothingToCompare) {
			t.Errorf("Embedded(%q) err = %v, want ErrNothingToCompare", in, err)
		}
	}
	if _, err := Embedded("сборка без версии"); !errors.Is(err, ErrBadVersion) {
		t.Fatalf("Embedded(placeholder) err = %v, want ErrBadVersion", err)
	}
	got, err := Embedded("1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Major != 1 || got.Minor != 1 || got.Patch != 0 {
		t.Fatalf("Embedded(1.1.0) = %+v", got)
	}
	if _, err := Embedded("devel"); !errors.Is(err, ErrBadVersion) {
		t.Fatalf("Embedded(devel) err = %v, want ErrBadVersion", err)
	}
}
