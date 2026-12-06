# HTTPS and proxies

## The certificate

verso serves HTTPS with a certificate it signs itself, so your browser warns on the first visit. Compare the
SHA-256 fingerprint verso prints with the one in the browser's certificate details, then accept it.

The key and certificate are kept in `.verso/tls.pem` in your home directory (`%USERPROFILE%\.verso` on
Windows). verso renews the certificate when it starts and finds it close to expiry (within 30 days), so a
long-running instance should be restarted now and then. **Never share that file.**

`--http` serves plain HTTP instead, for a machine where nothing else can reach the port.

## Behind a reverse proxy

Run the proxy on the same machine and tell verso the address people use:

```bash
verso --http --public-url https://notes.example.com ~/notes
```

The proxy must pass the `Host` header on, and verso needs a host name of its own, not a sub-path. For nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:63827;
    proxy_set_header Host $http_host;
    client_max_body_size 64m;   # a PDF export of a long document with diagrams can reach 54 MB
}
```

> **Warning:** this puts a tool that changes your files on the network. Use HTTPS on the proxy and the proxy's
> own authentication. verso has no passwords.

If requests are refused, verso says why in its terminal: for example that a request names another host than
the one it expects, which is what a proxy that does not pass `Host` on causes.
