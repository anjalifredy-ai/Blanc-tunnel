package main

import (
	"bufio"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

const udpMagic = "BLUD"
const maxDatagram = 65507

type registry struct {
	mu sync.RWMutex
	sessions map[string]*yamux.Session
}
func newRegistry() *registry { return &registry{sessions: make(map[string]*yamux.Session)} }
func (r *registry) set(host string, s *yamux.Session) { r.mu.Lock(); defer r.mu.Unlock(); r.sessions[normalizeHost(host)] = s }
func (r *registry) remove(host string, s *yamux.Session) { r.mu.Lock(); defer r.mu.Unlock(); key:=normalizeHost(host); if r.sessions[key]==s { delete(r.sessions,key) } }
func (r *registry) get(host string) *yamux.Session { r.mu.RLock(); defer r.mu.RUnlock(); s:=r.sessions[normalizeHost(host)]; if s==nil || s.IsClosed(){return nil}; return s }
func normalizeHost(host string) string { host=strings.ToLower(strings.TrimSpace(host)); if i:=strings.IndexByte(host,0); i>=0 {host=host[:i]}; return strings.TrimSuffix(host,".") }

type udpPeer struct {
	stream net.Conn
	addr *net.UDPAddr
	mu sync.Mutex
	lastSeen atomic.Int64
}

func main() {
	regionID:=flag.String("region","custom","deployment region label (for example in-mum)")
	controlAddr:=flag.String("control",":7000","agent control listen address")
	publicAddr:=flag.String("public",":25565","public Minecraft Java TCP listen address")
	bedrockAddr:=flag.String("bedrock",":19132","public Minecraft Bedrock UDP listen address; empty disables UDP")
	bedrockHost:=flag.String("bedrock-hostname","","hostname registered by the single Bedrock tunnel on this relay")
	token:=flag.String("token","","shared agent authentication token")
	certFile:=flag.String("tls-cert","","TLS certificate PEM")
	keyFile:=flag.String("tls-key","","TLS private key PEM")
	flag.Parse()
	if *token=="" || *certFile=="" || *keyFile=="" { log.Fatal("-token, -tls-cert and -tls-key are required") }
	cert,err:=tls.LoadX509KeyPair(*certFile,*keyFile); if err!=nil {log.Fatalf("load TLS certificate: %v",err)}
	tlsConfig:=&tls.Config{Certificates:[]tls.Certificate{cert},MinVersion:tls.VersionTLS12}
	control,err:=net.Listen("tcp",*controlAddr); if err!=nil {log.Fatalf("listen control: %v",err)}; defer control.Close()
	public,err:=net.Listen("tcp",*publicAddr); if err!=nil {log.Fatalf("listen public: %v",err)}; defer public.Close()
	routes:=newRegistry()
	go acceptPlayers(public,routes)
	if *bedrockAddr!="" {
		if normalizeHost(*bedrockHost)=="" { log.Fatal("-bedrock-hostname is required when Bedrock UDP listener is enabled") }
		udpAddr,err:=net.ResolveUDPAddr("udp",*bedrockAddr); if err!=nil {log.Fatalf("resolve Bedrock UDP address: %v",err)}
		udpConn,err:=net.ListenUDP("udp",udpAddr); if err!=nil {log.Fatalf("listen Bedrock UDP: %v",err)}
		defer udpConn.Close()
		go serveBedrockUDP(udpConn,routes,normalizeHost(*bedrockHost))
		log.Printf("Bedrock UDP listening: %s -> %s",*bedrockAddr,*bedrockHost)
	}
	log.Printf("Blanc Relay listening: region=%s control=%s Java=%s",*regionID,*controlAddr,*publicAddr)
	for { raw,err:=control.Accept(); if err!=nil {log.Printf("control accept: %v",err); continue}; go handleAgent(raw,tlsConfig,*token,routes) }
}

func handleAgent(raw net.Conn,config *tls.Config,token string,routes *registry) {
	conn:=tls.Server(raw,config); defer conn.Close(); _=conn.SetDeadline(time.Now().Add(15*time.Second))
	if err:=conn.Handshake(); err!=nil {log.Printf("TLS handshake: %v",err); return}
	tokenLine,err:=readControlLine(conn,512)
	if err!=nil || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(tokenLine)),[]byte(token))!=1 {_,_=io.WriteString(conn,"DENIED\n"); return}
	hostLine,err:=readControlLine(conn,256); if err!=nil {_,_=io.WriteString(conn,"DENIED\n"); return}
	host:=normalizeHost(hostLine); if !validHostname(host) {_,_=io.WriteString(conn,"DENIED\n"); return}
	_,_=io.WriteString(conn,"OK\n"); _=conn.SetDeadline(time.Time{})
	session,err:=yamux.Server(conn,nil); if err!=nil {log.Printf("yamux session for %s: %v",host,err); return}
	routes.set(host,session); log.Printf("agent registered hostname=%s remote=%s",host,raw.RemoteAddr())
	<-session.CloseChan(); routes.remove(host,session); log.Printf("agent disconnected hostname=%s",host)
}

func acceptPlayers(listener net.Listener,routes *registry) {
	for {conn,err:=listener.Accept(); if err!=nil {log.Printf("public accept: %v",err); continue}; go routePlayer(conn,routes)}
}
func routePlayer(player net.Conn,routes *registry) {
	defer player.Close(); _=player.SetDeadline(time.Now().Add(10*time.Second)); reader:=bufio.NewReader(player)
	handshake,host,err:=readHandshake(reader); if err!=nil {return}
	session:=routes.get(host); if session==nil {log.Printf("no active tunnel for hostname=%s",host); return}
	_=player.SetDeadline(time.Time{}); stream,err:=session.Open(); if err!=nil {log.Printf("open stream for %s: %v",host,err); return}; defer stream.Close()
	if _,err:=stream.Write(handshake); err!=nil {return}
	done:=make(chan struct{},2)
	go func(){_,_=io.Copy(stream,reader); _=stream.Close(); done<-struct{}{}}()
	go func(){_,_=io.Copy(player,stream); done<-struct{}{}}()
	<-done
}

func serveBedrockUDP(conn *net.UDPConn,routes *registry,hostname string) {
	peers:=make(map[string]*udpPeer); var mu sync.Mutex
	go func(){ ticker:=time.NewTicker(30*time.Second); defer ticker.Stop(); for range ticker.C {now:=time.Now().UnixNano(); mu.Lock(); for key,p:=range peers {if now-p.lastSeen.Load()>120*int64(time.Second) {delete(peers,key); _=p.stream.Close()}}; mu.Unlock() }}()
	buf:=make([]byte,maxDatagram)
	for {
		n,addr,err:=conn.ReadFromUDP(buf); if err!=nil {log.Printf("Bedrock UDP read: %v",err); continue}; if n==0 {continue}
		session:=routes.get(hostname); if session==nil {continue}
		key:=addr.String()
		mu.Lock(); peer:=peers[key]
		if peer==nil {
			stream,openErr:=session.Open()
			if openErr!=nil {mu.Unlock(); log.Printf("open Bedrock stream: %v",openErr); continue}
			if _,openErr=io.WriteString(stream,udpMagic); openErr!=nil {_=stream.Close(); mu.Unlock(); continue}
			peer=&udpPeer{stream:stream,addr:addr}; peer.lastSeen.Store(time.Now().UnixNano()); peers[key]=peer
			go readBedrockReplies(conn,peer,func(){mu.Lock(); if peers[key]==peer {delete(peers,key)}; mu.Unlock()})
		}
		peer.lastSeen.Store(time.Now().UnixNano())
		mu.Unlock()
		peer.mu.Lock(); err=writeDatagram(peer.stream,buf[:n]); peer.mu.Unlock()
		if err!=nil {mu.Lock(); if peers[key]==peer {delete(peers,key)}; mu.Unlock(); _=peer.stream.Close()}
	}
}

func readBedrockReplies(conn *net.UDPConn,peer *udpPeer,onClose func()) {
	defer onClose(); defer peer.stream.Close()
	for {packet,err:=readDatagram(peer.stream); if err!=nil {return}; peer.lastSeen.Store(time.Now().UnixNano()); if _,err=conn.WriteToUDP(packet,peer.addr); err!=nil {return}}
}

func writeDatagram(w io.Writer,p []byte) error {
	if len(p)==0 || len(p)>maxDatagram {return fmt.Errorf("invalid UDP datagram length %d",len(p))}
	var header [2]byte; binary.BigEndian.PutUint16(header[:],uint16(len(p)))
	if err:=writeAll(w,header[:]); err!=nil {return err}; return writeAll(w,p)
}
func writeAll(w io.Writer,p []byte) error { for len(p)>0 { n,err:=w.Write(p); if err!=nil{return err}; if n==0{return io.ErrShortWrite}; p=p[n:] }; return nil }

func readDatagram(r io.Reader) ([]byte,error) {
	var header [2]byte; if _,err:=io.ReadFull(r,header[:]); err!=nil {return nil,err}
	n:=int(binary.BigEndian.Uint16(header[:])); if n==0 || n>maxDatagram {return nil,fmt.Errorf("invalid framed UDP length %d",n)}
	p:=make([]byte,n); _,err:=io.ReadFull(r,p); return p,err
}

func readHandshake(r *bufio.Reader) ([]byte,string,error) {
	packetLength,prefix,err:=readVarInt(r); if err!=nil{return nil,"",err}
	if packetLength<1 || packetLength>8192{return nil,"",fmt.Errorf("invalid handshake packet length %d",packetLength)}
	payload:=make([]byte,packetLength); if _,err:=io.ReadFull(r,payload); err!=nil{return nil,"",err}
	offset:=0; packetID,n,err:=decodeVarInt(payload); if err!=nil || packetID!=0{return nil,"",fmt.Errorf("not a Minecraft handshake")}; offset+=n
	_,n,err=decodeVarInt(payload[offset:]); if err!=nil{return nil,"",err}; offset+=n
	hostLength,n,err:=decodeVarInt(payload[offset:]); if err!=nil{return nil,"",err}; offset+=n
	if hostLength<1 || hostLength>255 || offset+hostLength>len(payload){return nil,"",fmt.Errorf("invalid handshake hostname")}
	host:=normalizeHost(string(payload[offset:offset+hostLength])); if !validHostname(host) { return nil,"",fmt.Errorf("invalid handshake hostname") }; return append(prefix,payload...),host,nil
}
func readVarInt(r *bufio.Reader)(int,[]byte,error) {
	var value int; var raw []byte
	for i:=0;i<5;i++ {b,err:=r.ReadByte(); if err!=nil{return 0,nil,err}; raw=append(raw,b); value|=int(b&0x7f)<<(7*i); if b&0x80==0{return value,raw,nil}}
	return 0,nil,fmt.Errorf("VarInt too long")
}
func decodeVarInt(data []byte)(int,int,error) {
	var value int
	for i:=0;i<5 && i<len(data);i++ {b:=data[i]; value|=int(b&0x7f)<<(7*i); if b&0x80==0{return value,i+1,nil}}
	return 0,0,fmt.Errorf("invalid VarInt")
}
func readControlLine(conn net.Conn,limit int)(string,error) {
	buf:=make([]byte,0,64); one:=[]byte{0}
	for len(buf)<limit {if _,err:=io.ReadFull(conn,one);err!=nil{return "",err}; if one[0]=='\n'{return string(buf),nil}; if one[0]!='\r'{buf=append(buf,one[0])}}
	return "",fmt.Errorf("control line exceeds %d bytes",limit)
}

func validHostname(host string) bool {
	if len(host)<3 || len(host)>253 || !strings.Contains(host,".") { return false }
	for _,label:=range strings.Split(host,".") {
		if len(label)<1 || len(label)>63 || label[0]=='-' || label[len(label)-1]=='-' { return false }
		for _,c:=range label { if !(c>='a' && c<='z') && !(c>='0' && c<='9') && c!='-' { return false } }
	}
	return true
}
