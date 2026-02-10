package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sanity-io/litter"
)

const OAUTH = "207646673902501888"

var debug bool

var authcode string
var cfgdir, _ = os.UserConfigDir()
var authfile = path.Join(cfgdir, "duck-authcode")
var conn *websocket.Conn
var loggedIn = false

func init() {
	flag.BoolVar(&debug, "d", false, "enables debug logging")
	flag.Parse()
}

type IPCReq struct {
	Command string         `json:"cmd"`
	Args    map[string]any `json:"args,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
	Event   string         `json:"evt,omitempty"`
	Nonce   string         `json:"nonce"`
}

func dbg(a ...any) {
	if debug {
		litter.D(a...)
	}
}

func reqAuth(access string) {
	authReq := IPCReq{Command: "AUTHENTICATE", Nonce: "biden"}
	authReq.Args = map[string]any{
		"access_token": access,
	}

	conn.WriteJSON(authReq)
}

func getPrevAuth() {
	authread, err := os.ReadFile(authfile)
	if err == nil {
		authcode = strings.TrimSpace(string(authread))
	}
}

func s2(rpcCode string) {
	streamkitReq := fmt.Sprintf(`{"code": "%s"}`, rpcCode)
	resp, err := http.Post("https://streamkit.discord.com/overlay/token", "application/json", bytes.NewBuffer([]byte(streamkitReq)))
	if err != nil {
		log.Println(err)
		return // fail
	}
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Println(err)
		return
		// fail
	}

	var streamkitResp struct {
		AccessToken string `json:"access_token"`
	}
	if err = json.Unmarshal(respBody, &streamkitResp); err != nil {
		// fuck
		log.Fatalln(err, string(respBody))
		// ??
	}

	os.WriteFile(authfile, []byte(streamkitResp.AccessToken), os.FileMode(int(0666)))
	reqAuth(streamkitResp.AccessToken)
}

func initReq() {
	authReq := IPCReq{Command: "AUTHORIZE", Nonce: "biden"}
	authReq.Args = map[string]any{
		"client_id": OAUTH,
		"scopes": []string{
			"rpc",
			"messages.read",
			"rpc.notifications.read",
			"identify",
		},
		"prompt": "none",
	}

	conn.WriteJSON(authReq)
}

func sub(toSubTo string, args map[string]any) {
	subReq := IPCReq{
		Command: "SUBSCRIBE",
		Event:   toSubTo,
		Args:    args,
		Nonce:   "biden",
	}

	conn.WriteJSON(subReq)
}

func unsub(toUnsubTo string, args map[string]any) {
	subReq := IPCReq{
		Command: "UNSUBSCRIBE",
		Event:   toUnsubTo,
		Args:    args,
		Nonce:   "biden",
	}

	conn.WriteJSON(subReq)
}

func subChannel(event, channel string) {
	sub(event, map[string]any{
		"channel_id": channel,
	})
}

func unsubChannel(event, channel string) {
	unsub(event, map[string]any{
		"channel_id": channel,
	})
}

var currentVChannel string

func subVoice(channel string) {
	if currentVChannel != "" {
		unsubVoice(currentVChannel)
	}
	currentVChannel = channel
	subChannel("VOICE_STATE_CREATE", channel)
	subChannel("VOICE_STATE_UPDATE", channel)
	subChannel("VOICE_STATE_DELETE", channel)
	subChannel("SPEAKING_START", channel)
	subChannel("SPEAKING_STOP", channel)
}

func unsubVoice(channel string) {
	currentVChannel = ""
	unsubChannel("VOICE_STATE_CREATE", channel)
	unsubChannel("VOICE_STATE_UPDATE", channel)
	unsubChannel("VOICE_STATE_DELETE", channel)
	unsubChannel("SPEAKING_START", channel)
	unsubChannel("SPEAKING_STOP", channel)
}

func getCurrentVc() {
	curVc := IPCReq{
		Command: "GET_SELECTED_VOICE_CHANNEL",
		Nonce:   "biden",
	}

	conn.WriteJSON(curVc)
}

type UserStatus uint

const (
	Unmuted UserStatus = iota
	Muted
	Deafened
)

type VoiceMember struct {
	Avatar     string     `json:"avatar"`
	GlobalName string     `json:"global_name"`
	ID         string     `json:"id"`
	Username   string     `json:"username"`
	Talking    bool       `json:"talking"`
	Nick       string     `json:"nick"`
	Status     UserStatus `json:"status"`
}

var me VoiceMember

type VoiceState struct {
	Deaf     bool `json:"deaf"`
	Mute     bool `json:"mute"`
	SelfDeaf bool `json:"self_deaf"`
	SelfMute bool `json:"self_mute"`
}

func (vs *VoiceState) vsToStatus() UserStatus {
	if vs.Deaf || vs.SelfDeaf {
		return Deafened
	} else if vs.Mute || vs.SelfMute {
		return Muted
	}
	return Unmuted
}

type VoiceUpdate struct {
	Mute        bool   `json:"mute"`
	Nick        string `json:"nick"`
	VoiceMember `json:"user"`
	VoiceState  `json:"voice_state"`
}

type IVResp struct {
	ChannelName string        `json:"channel_name"`
	ChannelId   string        `json:"channel_id"`
	GuildId     string        `json:"guild_id"`
	Members     []VoiceMember `json:"members"`
}

var VoiceResp IVResp

func (iv *IVResp) sort() {
	sort.Slice(iv.Members, func(i, j int) bool {
		return strings.Compare(iv.Members[i].Nick, iv.Members[j].Nick) > 0
	})
}

func (iv *IVResp) add(vm VoiceMember) {
	iv.Members = append(iv.Members, vm)
	dbg(iv.Members)
	iv.sort()
	sendVoiceUpdate()
}

func (iv *IVResp) remove(uid string) {
	var newMemList []VoiceMember
	for _, member := range iv.Members {
		if member.ID != uid {
			newMemList = append(newMemList, member)
			break
		}
	}
	iv.Members = newMemList
	sendVoiceUpdate()
}

func (iv *IVResp) userChange(vm VoiceMember) {
	for i, member := range iv.Members {
		if member.ID == vm.ID {
			iv.Members[i] = vm
			iv.sort()
			sendVoiceUpdate()
			return
		}
	}

	iv.add(vm)
}

func (iv *IVResp) talkingUpdate(uid string, talking bool) {
	for i, member := range iv.Members {
		if member.ID == uid {
			iv.Members[i].Talking = talking
			sendVoiceUpdate()
			break
		}
	}
}

func sendVoiceUpdate() {
	resp, _ := json.Marshal(VoiceResp) // i'd prefer to export to string() but eh
	fmt.Println(string(resp))
}

func reqMute() {
	i := IPCReq{Command: "GET_VOICE_SETTINGS", Nonce: "mute"}

	conn.WriteJSON(i)
}

func reqDeafen() {
	i := IPCReq{Command: "GET_VOICE_SETTINGS", Nonce: "deafen"}

	conn.WriteJSON(i)
}

var rtdir, rtOk = os.LookupEnv("XDG_RUNTIME_DIR")
var ipcPath = path.Join(rtdir, "duck-ipc")

func ipcClient(tellmewhattodoNOW string) error {
	if !rtOk {
		return fmt.Errorf("broski")
	}

	switch tellmewhattodoNOW {
	case "mute", "deafen":
		break
	case "m":
		tellmewhattodoNOW = "mute"
	case "d":
		tellmewhattodoNOW = "deafen"
	case "1":
		break
	default:
		log.Fatalln("invalid, please enter one of 'd, deafen, m, mute'")
	}

	uconn, err := net.Dial("unix", ipcPath)
	if err != nil {
		if tellmewhattodoNOW != "1" {
			log.Println("error connecting to socket, probably daemon not running:", err)
		}
		return err
	}

	uconn.Write([]byte(tellmewhattodoNOW))
	uconn.Close()

	return nil
}

func ipcLoop() {
	if !rtOk {
		return
	}

	socket, err := net.Listen("unix", ipcPath)
	if err != nil {
		if ipcClient("1") == nil {
			log.Fatalln("error creating socket, already in use:", err)
		}
		// replace socket
		os.Remove(ipcPath)
		socket, err = net.Listen("unix", ipcPath)
		if err != nil {
			log.Fatalln("error creating socket after removing old one:", err)
		}
	}
	defer socket.Close()

	log.Println("daemon started, listening on" + ipcPath)

	for {
		uconn, err := socket.Accept()
		if err != nil {
			log.Println("error accepting connection:", err)
			continue
		}

		buf, err := io.ReadAll(uconn)
		str := string(buf)

		switch str {
		case "mute":
			reqMute()
		case "deafen":
			reqDeafen()
		}

		uconn.Close()
	}
}

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	if len(os.Args) != 1 {
		ipcClient(os.Args[1])
		return
	}

	getPrevAuth()

	headers := http.Header{}
	headers.Add("Origin", "http://localhost:3000")

	var err error
	conn, _, err = websocket.DefaultDialer.Dial("ws://127.0.0.1:6463/?v=1&client_id="+OAUTH, headers)
	if err != nil {
		log.Fatalln(err)
	}
	defer conn.Close()

	go ipcLoop()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			log.Println(err)
			continue
		}

		var zz IPCReq
		json.Unmarshal(message, &zz)

		switch zz.Command {
		case "DISPATCH":
			switch zz.Event {
			case "READY":
				if authcode != "" {
					reqAuth(authcode)
					continue
				}
				initReq()
				continue

			// VOICE
			case "VOICE_STATE_UPDATE", "VOICE_STATE_CREATE":
				// this can mean join, mute, init of voice, deafen, etc.
				dataB, _ := json.Marshal(zz.Data)
				vu := VoiceUpdate{}
				json.Unmarshal(dataB, &vu)
				vm := vu.VoiceMember
				vm.Nick = vu.Nick
				vm.Talking = false
				vm.Status = vu.VoiceState.vsToStatus()
				VoiceResp.userChange(vm)
			case "VOICE_STATE_DELETE":
				dataB, _ := json.Marshal(zz.Data)
				vu := VoiceUpdate{}
				json.Unmarshal(dataB, &vu)
				VoiceResp.remove(vu.ID)
			case "SPEAKING_START":
				VoiceResp.talkingUpdate(zz.Data["user_id"].(string), true)
			case "SPEAKING_STOP":
				VoiceResp.talkingUpdate(zz.Data["user_id"].(string), false)
			case "VOICE_CHANNEL_SELECT":
				if zz.Data["channel_id"] == nil {
					unsubVoice(currentVChannel)
					VoiceResp = IVResp{}
					sendVoiceUpdate()
					continue
				}
				getCurrentVc()
			default:
				log.Println("Unhandled dispatch:" + zz.Event)
				dbg(zz)
			}

		case "AUTHORIZE":
			s2(zz.Data["code"].(string))
		case "AUTHENTICATE":
			if zz.Event == "ERROR" {
				os.Remove(authfile)
				authcode = ""
				initReq()
			} else {
				// logged in
				loggedIn = true
				log.Println("we're fucking good lets go")
				dbg(zz)
				getCurrentVc()
				sub("VOICE_CHANNEL_SELECT", map[string]any{})
			}
		case "GET_SELECTED_VOICE_CHANNEL":
			if zz.Data["id"] == nil {
				log.Println("not in vc....")
				continue
			}
			cid := zz.Data["id"].(string)
			gname := zz.Data["name"].(string)
			gid := zz.Data["guild_id"].(string)
			VoiceResp.ChannelId = cid
			VoiceResp.ChannelName = gname
			VoiceResp.GuildId = gid
			subVoice(cid)
		case "GET_VOICE_SETTINGS":
			switch zz.Nonce {
			case "mute":
				req := IPCReq{
					Command: "SET_VOICE_SETTINGS",
					Nonce:   "biden",
					Args: map[string]any{
						"mute": !zz.Data["mute"].(bool),
					},
				}
				conn.WriteJSON(req)
			case "deafen":
				req := IPCReq{
					Command: "SET_VOICE_SETTINGS",
					Nonce:   "biden",
					Args: map[string]any{
						"deaf": !zz.Data["deaf"].(bool),
					},
				}
				conn.WriteJSON(req)
			}
		default:
			log.Println("Unhandled command:" + zz.Command)
			dbg(zz)
		}

		if !loggedIn {
			time.Sleep(250 * time.Millisecond)
		}
	}
}
