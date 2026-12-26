package main

import (
 "bytes"
 "testing"
)

func TestDatagramFrameRoundTrip(t *testing.T) {
 payload:=[]byte{0x01,0x02,0x03,0xfe,0xff}
 var frame bytes.Buffer
 if err:=writeDatagram(&frame,payload);err!=nil{t.Fatalf("writeDatagram: %v",err)}
 got,err:=readDatagram(&frame);if err!=nil{t.Fatalf("readDatagram: %v",err)}
 if !bytes.Equal(got,payload){t.Fatalf("round trip = %v, want %v",got,payload)}
}

func TestReadDatagramRejectsZeroLength(t *testing.T) {
 if _,err:=readDatagram(bytes.NewReader([]byte{0,0}));err==nil{t.Fatal("expected zero-length frame to be rejected")}
}

func TestWriteDatagramRejectsEmptyPayload(t *testing.T) {
 if err:=writeDatagram(&bytes.Buffer{},nil);err==nil{t.Fatal("expected empty datagram to be rejected")}
}
