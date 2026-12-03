// Package testssh is an in-process SSH server for module tests.
// It is not a production bastion and it does not accept any host key.
package testssh

import (
	"bytes"
	"errors"
	"net"
	"os/exec"
	"sync"
	"sync/atomic"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server accepts one test user with a public key or a password.
type Server struct {
	User      string
	Password  string
	PublicKey ssh.PublicKey
	HostKey   ssh.Signer
	Dir       string
	Drop      bool
	Commands  atomic.Int32
	listener  net.Listener
	done      chan struct{}
	wg        sync.WaitGroup
}

// Addr is the host:port the client should dial.
func (s *Server) Addr() string {
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// Start listens on 127.0.0.1.
func (s *Server) Start() error {
	if s.HostKey == nil || s.User == "" {
		return errors.New("test ssh server is incomplete")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.listener = listener
	s.done = make(chan struct{})
	config := &ssh.ServerConfig{}
	config.AddHostKey(s.HostKey)
	if s.PublicKey != nil {
		key := s.PublicKey
		config.PublicKeyCallback = func(meta ssh.ConnMetadata, offered ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() != s.User || !bytes.Equal(offered.Marshal(), key.Marshal()) {
				return nil, errors.New("rejected")
			}
			return nil, nil
		}
	}
	if s.Password != "" {
		password := s.Password
		user := s.User
		config.PasswordCallback = func(meta ssh.ConnMetadata, offered []byte) (*ssh.Permissions, error) {
			if meta.User() != user || string(offered) != password {
				return nil, errors.New("rejected")
			}
			return nil, nil
		}
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.serve(conn, config)
			}()
		}
	}()
	return nil
}

// Close stops the listener and closes active connections by exiting the process handlers.
func (s *Server) Close() {
	if s.listener != nil {
		_ = s.listener.Close()
	}
	s.wg.Wait()
}

func (s *Server) serve(conn net.Conn, config *ssh.ServerConfig) {
	server, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		_ = conn.Close()
		return
	}
	defer server.Close()
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "unknown")
			continue
		}
		channel, requests, err := incoming.Accept()
		if err != nil {
			continue
		}
		go s.session(channel, requests)
	}
}

func (s *Server) session(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for req := range requests {
		switch req.Type {
		case "exec":
			var payload struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
				_ = req.Reply(false, nil)
				return
			}
			_ = req.Reply(true, nil)
			s.Commands.Add(1)
			if s.Drop {
				return
			}
			cmd := exec.Command("sh", "-c", payload.Command)
			if s.Dir != "" {
				cmd.Dir = s.Dir
			}
			cmd.Stdout = channel
			cmd.Stderr = channel.Stderr()
			err := cmd.Run()
			status := uint32(0)
			if err != nil {
				status = 1
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					status = uint32(exit.ExitCode())
				}
			}
			_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: status}))
			return
		case "subsystem":
			var payload struct{ Name string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil || payload.Name != "sftp" {
				_ = req.Reply(false, nil)
				return
			}
			_ = req.Reply(true, nil)
			server, err := sftp.NewServer(channel)
			if err != nil {
				return
			}
			_ = server.Serve()
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}
