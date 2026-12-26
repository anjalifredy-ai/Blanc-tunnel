package main

import (
 "flag"
 "fmt"
 "net"
 "os"
 "strings"
)

func main() {
 name:=flag.String("name","","short server name, e.g. survival")
 ip:=flag.String("ip","","public IPv4 address of the Blanc relay")
 zone:=flag.String("zone","sslip.io","wildcard DNS zone (default: sslip.io)")
 flag.Parse()
 host,err:=hostname(*name,*ip,*zone)
 if err!=nil {fmt.Fprintln(os.Stderr,"blanc-hostname:",err);os.Exit(2)}
 fmt.Println(host)
}

func hostname(name,ip,zone string)(string,error) {
 name=strings.ToLower(strings.TrimSpace(name)); zone=strings.ToLower(strings.Trim(strings.TrimSpace(zone),"."))
 if len(name)<1 || len(name)>40 {return "",fmt.Errorf("name must be 1-40 characters")}
 for i,c:=range name {if !(c>='a'&&c<='z') && !(c>='0'&&c<='9') && !(c=='-'&&i>0&&i<len(name)-1) {return "",fmt.Errorf("name must contain only letters, numbers and interior hyphens")}}
 parsed:=net.ParseIP(strings.TrimSpace(ip)); if parsed==nil || parsed.To4()==nil {return "",fmt.Errorf("a public IPv4 address is required")}
 if !validDNSZone(zone) {return "",fmt.Errorf("invalid DNS zone")}
 return name+"."+parsed.To4().String()+"."+zone,nil
}

func validDNSZone(zone string) bool {
 if len(zone)<3 || len(zone)>200 || !strings.Contains(zone,".") {return false}
 for _,label:=range strings.Split(zone,".") {if len(label)<1 || len(label)>63 || label[0]=='-' || label[len(label)-1]=='-' {return false};for _,c:=range label {if !(c>='a'&&c<='z') && !(c>='0'&&c<='9') && c!='-' {return false}}}
 return true
}
