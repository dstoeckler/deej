package deej

import (
	"reflect"
	"testing"

	"github.com/jfreymuth/pulse/proto"
	"go.uber.org/zap"
)

func TestPulseAudioSessionNames(t *testing.T) {
	sf := &paSessionFinder{logger: zap.NewNop().Sugar()}
	sessions := sf.audioSessions(
		proto.GetServerInfoReply{DefaultSinkName: "usb-speaker", DefaultSourceName: "usb-mic"},
		proto.GetSinkInfoListReply{{SinkName: "usb-speaker", Device: "USB Audio"}},
		proto.GetSourceInfoListReply{
			{SourceName: "usb-mic", Device: "USB Audio"},
			{SourceName: "loopback", MonitorSourceName: "usb-speaker"},
		},
		proto.GetSinkInputInfoListReply{
			{Properties: proto.PropList{"application.id": proto.PropListString("app.example")}},
		},
	)
	var keys []string
	for _, session := range sessions {
		keys = append(keys, session.Key())
	}
	if want := []string{"usb audio", "master", "mic", "usb audio (input)", "app.example"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("audio session names = %v, want %v", keys, want)
	}
	for _, index := range []int{1, 2} {
		if got := sessions[index].(*masterSession).streamIndex; got != proto.Undefined {
			t.Errorf("default audio target %q pinned to device index %d", sessions[index].Key(), got)
		}
	}
	if got := parseChannelVolumes(nil); got != -1 {
		t.Errorf("empty channel volume = %v, want -1", got)
	}
}

type testPulseRequest func(proto.RequestArgs, proto.Reply) error

func (request testPulseRequest) Request(args proto.RequestArgs, reply proto.Reply) error {
	return request(args, reply)
}

func TestPulseAudioFallsBackToClientProperties(t *testing.T) {
	lookups := 0
	sf := &paSessionFinder{
		logger: zap.NewNop().Sugar(),
		client: testPulseRequest(func(args proto.RequestArgs, reply proto.Reply) error {
			lookups++
			if request, ok := args.(*proto.GetClientInfo); !ok || request.ClientIndex != 42 {
				t.Fatalf("unexpected client lookup %+v", args)
			}
			reply.(*proto.GetClientInfoReply).Properties = proto.PropList{
				"application.name": proto.PropListString("Player"),
			}
			return nil
		}),
	}
	sessions := sf.audioSessions(proto.GetServerInfoReply{}, nil, nil, proto.GetSinkInputInfoListReply{
		{ClientIndex: 42, SinkInputIndex: 1},
		{ClientIndex: 42, SinkInputIndex: 2},
		{ClientIndex: 42, SinkInputIndex: 3, Properties: proto.PropList{
			"application.process.binary": proto.PropListString("stream-name"),
		}},
	})
	if len(sessions) != 3 || sessions[0].Key() != "player" || sessions[1].Key() != "player" ||
		sessions[2].Key() != "stream-name" || lookups != 1 {
		t.Fatalf("unexpected sessions or repeated client lookup: got %d sessions and %d lookups", len(sessions), lookups)
	}
}

func TestPulseAudioMasterFollowsDefaultOutput(t *testing.T) {
	var defaultIndex uint32
	var written []uint32
	client := testPulseRequest(func(args proto.RequestArgs, reply proto.Reply) error {
		switch request := args.(type) {
		case *proto.GetSinkInfo:
			if request.SinkIndex != proto.Undefined {
				t.Fatalf("default device lookup used fixed index %d", request.SinkIndex)
			}
			endpoint := reply.(*proto.GetSinkInfoReply)
			endpoint.SinkIndex = defaultIndex
			endpoint.Channels = 2
		case *proto.SetSinkVolume:
			if len(request.ChannelVolumes) != 2 {
				t.Fatalf("wrong channel count: %v", request.ChannelVolumes)
			}
			written = append(written, request.SinkIndex)
		default:
			t.Fatalf("unexpected PulseAudio request %+v", args)
		}
		return nil
	})
	session := newMasterSession(zap.NewNop().Sugar(), client, proto.Undefined, 0, true, masterSessionName)
	for _, index := range []uint32{7, 12} {
		defaultIndex = index
		if err := session.SetVolume(0.5); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(written, []uint32{7, 12}) {
		t.Fatalf("volume writes went to %v, want [7 12]", written)
	}
}
