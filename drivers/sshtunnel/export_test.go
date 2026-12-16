package sshtunnel

import "golang.org/x/crypto/ssh"

func (c *Client) SSH() *ssh.Client { return c.client }

func (c *Client) Proxy(listen int, engine EngineAddress) (*Proxy, error) {
	p, err := newProxy(listen)
	if err != nil {
		return nil, err
	}
	p.attach(c, engine)
	return p, nil
}
