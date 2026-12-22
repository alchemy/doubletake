package airplay

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

type recoveryPCMReader struct {
	reads           int
	staleAfterFirst bool
}

func (r *recoveryPCMReader) ReadPCMFrame(dst []byte) (time.Time, error) {
	r.reads++
	clear(dst)
	if r.reads == 1 {
		return time.Now(), nil
	}
	if r.staleAfterFirst {
		return time.Now().Add(-time.Second), nil
	}
	return time.Time{}, io.EOF
}

func TestStreamAudioRecoversStaleCaptureWithoutClosingTransport(t *testing.T) {
	listen := func() net.PacketConn {
		t.Helper()
		c, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	data, peer, control, controlPeer := listen(), listen(), listen(), listen()
	videoReady := make(chan struct{})
	close(videoReady)
	session := &MirrorSession{firstFrameSent: videoReady, timingProtocol: timingProtocolNTP}
	stream := &AudioStream{conn: data, ctrlConn: control, remoteAddr: peer.LocalAddr().(*net.UDPAddr), ctrlAddr: controlPeer.LocalAddr().(*net.UDPAddr), spf: 352, ct: byte(AudioCodecALAC), latencySamples: 4410, securityMode: audioSecurityLegacyAES}
	done := make(chan struct{})
	oldReader := &recoveryPCMReader{staleAfterFirst: true}
	capture := &AudioCapture{pcmFrames: oldReader, waitCh: done, codec: AudioCodecALAC, cancel: func() { close(done) }}
	freshDone := make(chan struct{})
	fresh := &AudioCapture{pcmFrames: &recoveryPCMReader{}, waitCh: freshDone, codec: AudioCodecALAC, cancel: func() { close(freshDone) }}
	restarts := 0
	capture.restart = func(context.Context) (*AudioCapture, error) {
		restarts++
		if !capture.stopped {
			t.Error("old capture still running during restart")
		}
		return fresh, nil
	}
	err := session.StreamAudio(context.Background(), capture, stream)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("stream error %v, want fresh capture EOF", err)
	}
	if restarts != 1 || oldReader.reads != maximumInitialCatchupFrames+1 {
		t.Fatalf("restarts=%d old reads=%d", restarts, oldReader.reads)
	}
	if !fresh.stopped {
		t.Fatal("replacement capture leaked")
	}
	// Both pre-stall and recovered audio must reach the same original transport.
	peer.SetReadDeadline(time.Now().Add(time.Second))
	for i := 0; i < 2; i++ {
		if _, _, err := peer.ReadFrom(make([]byte, 8192)); err != nil {
			t.Fatalf("missing audio packet %d: %v", i, err)
		}
	}
}
