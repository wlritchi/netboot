// Copyright 2016 Google Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tftp

import (
	"net"
	"runtime"
	"testing"
	"time"
)

func TestReplySourceAddress(t *testing.T) {
	// Only Linux routes all of 127.0.0.0/8 to the loopback interface
	// by default.
	if runtime.GOOS != "linux" {
		t.Skip("test needs 127.0.0.2 on the loopback interface")
	}

	l, err := net.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatalf("creating listener: %s", err)
	}
	defer l.Close()
	s := &Server{
		Handler:     ConstantHandler([]byte("test file")),
		InfoLog:     infoLog,
		TransferLog: transferLog,
	}
	go s.Serve(l)

	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("creating client socket: %s", err)
	}
	defer c.Close()
	// The kernel selects 127.0.0.1 as the source address for replies
	// to 127.0.0.1, so a reply from 127.0.0.2 shows that the server
	// used the request's destination address.
	server := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: l.LocalAddr().(*net.UDPAddr).Port}
	if _, err := c.WriteTo([]byte("\x00\x01foo\x00octet\x00"), server); err != nil {
		t.Fatalf("sending RRQ: %s", err)
	}

	if err := c.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 600)
	_, from, err := c.ReadFrom(buf)
	if err != nil {
		t.Fatalf("reading reply: %s", err)
	}
	if got := from.(*net.UDPAddr).IP; !got.Equal(server.IP) {
		t.Fatalf("reply came from %s, want %s", got, server.IP)
	}
}
