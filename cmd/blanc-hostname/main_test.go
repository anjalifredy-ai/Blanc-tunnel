package main

import "testing"

func TestHostnameBuildsFreeWildcardDNSName(t *testing.T) {
 got,err:=hostname("My-World","203.0.113.7","sslip.io")
 if err!=nil {t.Fatal(err)}
 if got!="my-world.203.0.113.7.sslip.io" {t.Fatalf("hostname = %q",got)}
}

func TestHostnameRejectsInvalidInputs(t *testing.T) {
 cases:=[][3]string{{"bad_name","203.0.113.7","sslip.io"},{"server","not-an-ip","sslip.io"},{"server","203.0.113.7","bad zone"},{"-bad","203.0.113.7","sslip.io"}}
 for _,tc:=range cases {if _,err:=hostname(tc[0],tc[1],tc[2]);err==nil {t.Errorf("expected invalid input rejected: %v",tc)}}
}
