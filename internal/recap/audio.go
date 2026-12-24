// Copyright 2026 The claude-year-recap Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package recap

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"sync"
	"time"

	oto "github.com/ebitengine/oto/v3"
)

const (
	bytesPerFrame = 8 // Two channels of 32-bit samples.
	// The music follows the picture. A smaller difference than this is left alone.
	maxDrift = 0.25
	fadeStep = 1.0 / (0.12 * sampleRate)
)

// track is the music as a stream that follows the picture. Every jump, pause
// and mute fades out first, since a cut in the sound would click.
type track struct {
	mu     sync.Mutex
	pcm    [][2]float32
	at     int  // Next frame to play.
	jump   int  // Frame to jump to once the sound has faded out, or -1.
	paused bool // Holds the position.
	muted  bool // Keeps the position moving.
	gain   float32
}

func newTrack(pcm [][2]float32) *track { return &track{pcm: pcm, jump: -1} }

// Read implements [io.Reader]. It never ends: after the music there is silence.
func (k *track) Read(b []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	n := len(b) / bytesPerFrame
	for i := range n {
		if k.gain == 0 && k.jump >= 0 {
			k.at, k.jump = k.jump, -1
		}
		if k.paused || k.muted || k.jump >= 0 {
			k.gain = max(k.gain-fadeStep, 0)
		} else {
			k.gain = min(k.gain+fadeStep, 1)
		}
		var v [2]float32
		if k.at < len(k.pcm) && (!k.paused || k.gain > 0) {
			v = k.pcm[k.at]
			k.at++
		}
		for ch := range 2 {
			binary.LittleEndian.PutUint32(b[i*bytesPerFrame+4*ch:], math.Float32bits(v[ch]*k.gain))
		}
	}
	return n * bytesPerFrame, nil
}

// follow moves the music to where the picture is, t seconds after the start.
func (k *track) follow(t float64, paused, muted bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.paused, k.muted = paused, muted
	want := int(t * sampleRate)
	switch {
	case k.jump >= 0:
		k.jump = want
	case math.Abs(float64(want-k.at)) > maxDrift*sampleRate:
		k.jump = want
	}
}

// openAudio starts k on the default output device. A machine without one gets
// an error and the recap plays without sound.
func openAudio(k *track) (stop func(), err error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate: sampleRate, ChannelCount: 2, Format: oto.FormatFloat32LE,
		BufferSize: 50 * time.Millisecond, ApplicationName: "Claude Code Year Recap",
	})
	if err != nil {
		return nil, err
	}
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		return nil, os.ErrDeadlineExceeded
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := ctx.NewPlayer(k)
	p.SetBufferSize(sampleRate / 10 * bytesPerFrame)
	p.Play()
	return func() {
		k.mu.Lock()
		k.muted = true
		k.mu.Unlock()
		// The fade needs this long to pass through the buffers.
		time.Sleep(250 * time.Millisecond)
		// This also keeps the player reachable, without which it would stop early.
		p.Pause()
	}, nil
}

// writeWAV writes pcm as a WAV file with 16-bit samples.
func writeWAV(w io.Writer, pcm [][2]float32) error {
	size := uint32(4 * len(pcm))
	b := make([]byte, 0, 44+size)
	le := binary.LittleEndian
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, 36+size)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1) // PCM.
	b = le.AppendUint16(b, 2)
	b = le.AppendUint32(b, sampleRate)
	b = le.AppendUint32(b, 4*sampleRate)
	b = le.AppendUint16(b, 4)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, size)
	for _, f := range pcm {
		for _, v := range f {
			b = le.AppendUint16(b, uint16(int16(math.Round(float64(min(max(v, -1), 1))*math.MaxInt16))))
		}
	}
	_, err := w.Write(b)
	return err
}
