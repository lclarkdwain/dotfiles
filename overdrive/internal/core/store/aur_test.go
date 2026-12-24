package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const aurAnswer = `{"type":"search","results":[
{"Name":"my-brave","PackageBase":"my-brave","Version":"1-1","Description":"a browser","NumVotes":900,"Maintainer":"x","LastModified":1700000000},
{"Name":"brave-beta","PackageBase":"brave-beta","Version":"1-1","Description":"browser","NumVotes":5,"Maintainer":null,"OutOfDate":1700000000},
{"Name":"brave-bin","PackageBase":"brave","Version":"2-1","Description":"Web browser","URL":"https://brave.com","NumVotes":1000,"Maintainer":"brave"},
{"Name":"--evil","PackageBase":"evil","Version":"1-1","Description":"brave browser","NumVotes":1},
{"Name":"brave-tool","PackageBase":"brave-tool","Version":"1-1","Description":"not it","NumVotes":7000}]}`

func withAUR(t *testing.T, answer func(path string) (string, error)) *[]string {
	asked := &[]string{}
	prev := AURGet
	AURGet = func(_ context.Context, path string) ([]byte, error) {
		*asked = append(*asked, path)
		s, err := answer(path)
		return []byte(s), err
	}
	t.Cleanup(func() { AURGet = prev })
	return asked
}

func TestSearchAUR(t *testing.T) {
	ctx := context.Background()
	asked := withAUR(t, func(string) (string, error) { return aurAnswer, nil })
	found, err := SearchAUR(ctx, []string{"web", "browser"}, nil)
	if err != nil || len(found) != 1 || found[0].Name != "brave-bin" || (*asked)[0] != "search/browser?by=name-desc" {
		t.Fatalf("%v, %v, asked %v", found, err, *asked)
	}
	found, _ = SearchAUR(ctx, []string{"brave"}, map[string]string{"brave-bin": "1-1"})
	var names []string
	for _, a := range found {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, " "); got != "brave-tool brave-bin brave-beta my-brave" {
		t.Errorf("order: %s", got)
	}
	if b := found[1]; !b.Installed || b.Source != AUR || b.AUR.Base != "brave" || b.AUR.Votes != 1000 {
		t.Errorf("%+v", b)
	}
	if b := found[2]; b.AUR.Maintainer != "" || b.AUR.OutOfDate == nil {
		t.Errorf("%+v", b.AUR)
	}
	*asked = nil
	if _, err := SearchAUR(ctx, []string{"a"}, nil); err == nil || len(*asked) != 0 {
		t.Errorf("one letter: %v, asked %v", err, *asked)
	}
	SearchAUR(ctx, []string{"a/../info?x"}, nil)
	if strings.Count((*asked)[0], "/") != 1 || strings.Count((*asked)[0], "?") != 1 {
		t.Errorf("the words reached the address unescaped: %s", (*asked)[0])
	}
	withAUR(t, func(string) (string, error) { return `{"type":"error","error":"Too many package results."}`, nil })
	if _, err := SearchAUR(ctx, []string{"python"}, nil); err == nil || !strings.Contains(err.Error(), "longer or rarer") {
		t.Errorf("too broad: %v", err)
	}
}

func TestDescribeAUR(t *testing.T) {
	ctx := context.Background()
	withAUR(t, func(string) (string, error) { return aurAnswer, nil })
	a, d, err := DescribeAUR(ctx, "brave-bin", nil)
	if err != nil || d.URL != "https://brave.com" || d.Version != "2-1" || a.AUR.Maintainer != "brave" {
		t.Errorf("%+v %+v %v", a, d, err)
	}
	if _, _, err := DescribeAUR(ctx, "brave", nil); !errors.Is(err, ErrNotOnAUR) {
		t.Errorf("a base name passed: %v", err)
	}
}
