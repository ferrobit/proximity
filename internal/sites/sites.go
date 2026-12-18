package sites

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"proximity/internal/config"
)

type LogFunc func(format string, arguments ...any)

// NOTE: Server answers the static sites: mihomo reaches it as an HTTP proxy on a local port
// (CONNECT, the user is the ID of the site the route points to), and every tunnel is served as
// a web server by the name the client asked for: the Host header, the TLS server name, or the
// target of CONNECT. A name of no site gets the site of the user.
type Server struct {
	mutex      sync.Mutex
	folder     string
	secret     string
	listener   net.Listener
	conns      *connQueue
	web        *http.Server
	statics    []config.Static
	statistics map[string]*Statistics
	authority  *authority
	logf       LogFunc
}

type Statistics struct {
	Requests int64 `json:"requests"`
	Errors   int64 `json:"errors"`
	Bytes    int64 `json:"bytes"`
	Refused  int64 `json:"refused"`
	Last     int64 `json:"last"`
}

type countingWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

type session struct {
	user   string
	target string
}

type sessionKey struct{}

type tunnelConn struct {
	net.Conn
	reader  io.Reader
	session session
}

type connQueue struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
	addr   net.Addr
}

const filesFolder = "files"
const MaxFileSize = 64 << 20
const keepUnused = time.Hour
const headerTimeout = 30 * time.Second
const handshakeByte = 0x16
const authorizationPrefix = "Basic "

func New(folder string, logf LogFunc) (*Server, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return nil, fmt.Errorf("failed to read random data: %w", err)
	} else if err = os.MkdirAll(filepath.Join(folder, filesFolder), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create directory '%v': %w", folder, err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to listen for static sites: %w", err)
	}
	server := &Server{folder: folder, secret: hex.EncodeToString(buffer), listener: listener,
		statics: []config.Static{}, statistics: map[string]*Statistics{}, logf: logf,
		authority: newAuthority(folder), conns: &connQueue{conns: make(chan net.Conn),
			closed: make(chan struct{}), addr: listener.Addr()}}
	server.web = &http.Server{Handler: http.HandlerFunc(server.serve),
		ReadHeaderTimeout: headerTimeout, ErrorLog: nil,
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			if tunnel, found := conn.(*tunnelConn); found {
				return context.WithValue(ctx, sessionKey{}, tunnel.session)
			}
			return ctx
		}}
	go server.web.Serve(server.conns)
	go server.accept()
	return server, nil
}

func (server *Server) Address() string {
	return server.listener.Addr().String()
}

func (server *Server) Port() int {
	return server.listener.Addr().(*net.TCPAddr).Port
}

func (server *Server) Folder() string {
	return server.folder
}

func (server *Server) Secret() string {
	return server.secret
}

func (server *Server) Close() {
	server.listener.Close()
	server.conns.Close()
	server.web.Close()
}

// NOTE: Only enabled sites answer; a request of a user that is no enabled site gets 502, as a
// proxy whose upstream is gone. The counters of a site that is gone are dropped.
func (server *Server) Apply(statics []config.Static) {
	result := []config.Static{}
	for _, static := range statics {
		if static.Enabled {
			result = append(result, static.Clone())
		}
	}
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.statics = result
	for id := range server.statistics {
		if !slices.ContainsFunc(statics, func(static config.Static) bool {
			return static.ID == id
		}) {
			delete(server.statistics, id)
		}
	}
}

func (server *Server) Statistics() map[string]Statistics {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	result := map[string]Statistics{}
	for id, counters := range server.statistics {
		result[id] = *counters
	}
	return result
}

func (server *Server) Rename(previous string, current string) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if counters, found := server.statistics[previous]; found && previous != current {
		server.statistics[current] = counters
		delete(server.statistics, previous)
	}
}

func (server *Server) ClearStatistics(id string) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	delete(server.statistics, id)
}

// NOTE: The body is stored under its SHA-256, so a file uploaded twice is kept once and the
// configuration refers to the content, not to a name.
func (server *Server) Store(reader io.Reader) (string, int64, error) {
	file, err := os.CreateTemp(filepath.Join(server.folder, filesFolder), ".upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("failed to create file: %w", err)
	}
	defer os.Remove(file.Name())
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, digest), io.LimitReader(reader, MaxFileSize+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", 0, fmt.Errorf("failed to write file: %w", err)
	} else if size > MaxFileSize {
		return "", 0, fmt.Errorf("file is larger than %v MB", MaxFileSize>>20)
	}
	hash := hex.EncodeToString(digest.Sum(nil))
	if err = os.Rename(file.Name(), server.path(hash)); err != nil {
		return "", 0, fmt.Errorf("failed to rename file: %w", err)
	}
	return hash, size, nil
}

func (server *Server) Open(hash string) (*os.File, error) {
	if !config.IsStaticHash(hash) {
		return nil, fmt.Errorf("invalid content hash '%v'", hash)
	}
	return os.Open(server.path(hash))
}

func (server *Server) Read(hash string) ([]byte, error) {
	file, err := server.Open(hash)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func (server *Server) Missing(hashes []string) []string {
	result := []string{}
	for _, hash := range hashes {
		if _, err := os.Stat(server.path(hash)); err != nil {
			result = append(result, hash)
		}
	}
	return result
}

// NOTE: An upload is referred to by the configuration only when its dialog is saved: a file
// nobody uses is removed after keepUnused.
func (server *Server) Clean(used []string, now time.Time) int {
	entries, err := os.ReadDir(filepath.Join(server.folder, filesFolder))
	if err != nil {
		return 0
	}
	removed := 0
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || slices.Contains(used, entry.Name()) || now.Sub(info.ModTime()) < keepUnused {
			continue
		} else if os.Remove(server.path(entry.Name())) == nil {
			removed++
		}
	}
	return removed
}

func (server *Server) Authority() ([]byte, error) {
	return server.authority.certificate()
}

func (server *Server) path(hash string) string {
	return filepath.Join(server.folder, filesFolder, hash)
}

func (server *Server) known(user string) bool {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return slices.ContainsFunc(server.statics, func(static config.Static) bool {
		return static.ID == user
	})
}

func (server *Server) find(host string, user string) (config.Static, bool) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if result, found := FindSite(server.statics, host); found {
		return result, true
	}
	for _, static := range server.statics {
		if static.ID == user {
			return static, true
		}
	}
	return config.Static{}, false
}

func (server *Server) count(id string, countFunc func(counters *Statistics)) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	counters, found := server.statistics[id]
	if !found {
		counters = &Statistics{}
		server.statistics[id] = counters
	}
	countFunc(counters)
}

func (server *Server) accept() {
	for {
		conn, err := server.listener.Accept()
		if err != nil {
			return
		}
		go server.handshake(conn)
	}
}

func (server *Server) handshake(conn net.Conn) {
	conn.SetDeadline(time.Now().Add(headerTimeout))
	reader := bufio.NewReader(conn)
	request, err := http.ReadRequest(reader)
	if err != nil {
		conn.Close()
		return
	}
	user, found := server.authorize(request.Header.Get("Proxy-Authorization"))
	if request.Method != http.MethodConnect {
		reply(conn, http.StatusMethodNotAllowed, "")
		return
	} else if !found {
		reply(conn, http.StatusProxyAuthRequired, "Proxy-Authenticate: Basic realm=\"proximity\"\r\n")
		return
	} else if !server.known(user) {
		reply(conn, http.StatusBadGateway, "")
		return
	}
	if _, err = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		conn.Close()
		return
	}
	tunnel := &tunnelConn{Conn: conn, reader: reader,
		session: session{user: user, target: hostName(request.Host)}}
	first, err := reader.Peek(1)
	if err != nil {
		conn.Close()
		return
	}
	conn.SetDeadline(time.Time{})
	if first[0] != handshakeByte {
		server.conns.Push(tunnel)
		return
	}
	secure := tls.Server(tunnel, &tls.Config{NextProtos: []string{"http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			return server.certificate(cmpName(hello.ServerName, tunnel.session.target), user)
		}})
	server.conns.Push(&tunnelConn{Conn: secure, reader: secure, session: tunnel.session})
}

// NOTE: A site without HTTPS has no certificate: the handshake fails at once, and a browser
// that tried https:// first (HTTPS-First, HTTPS Upgrades) goes on with http://.
func (server *Server) certificate(name string, user string) (*tls.Certificate, error) {
	static, found := server.find(name, user)
	if !found {
		return nil, fmt.Errorf("no site for host '%v'", name)
	} else if !static.HTTPS {
		server.count(static.ID, func(counters *Statistics) {
			counters.Refused++
		})
		return nil, fmt.Errorf("HTTPS is off for site '%v'", static.ID)
	}
	return server.authority.issue(name, time.Now())
}

func (server *Server) authorize(header string) (string, bool) {
	encoded, found := strings.CutPrefix(header, authorizationPrefix)
	if !found {
		return "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", false
	}
	user, password, found := strings.Cut(string(decoded), ":")
	if !found || subtle.ConstantTimeCompare([]byte(password), []byte(server.secret)) != 1 {
		return "", false
	}
	return user, true
}

func reply(conn net.Conn, status int, header string) {
	fmt.Fprintf(conn, "HTTP/1.1 %v %v\r\n%vContent-Length: 0\r\nConnection: close\r\n\r\n",
		status, http.StatusText(status), header)
	conn.Close()
}

func cmpName(first string, second string) string {
	if first != "" {
		return strings.ToLower(first)
	}
	return second
}

func hostName(host string) string {
	return config.NormalizeStaticHost(host)
}

func (server *Server) serve(writer http.ResponseWriter, request *http.Request) {
	current, _ := request.Context().Value(sessionKey{}).(session)
	host := cmpName(hostName(request.Host), current.target)
	site, found := server.find(host, current.user)
	if !found {
		http.Error(writer, fmt.Sprintf("No site for host '%v'", host), http.StatusNotFound)
		return
	}
	counter := &countingWriter{ResponseWriter: writer, status: http.StatusOK}
	defer server.count(site.ID, func(counters *Statistics) {
		counters.Requests, counters.Bytes = counters.Requests+1, counters.Bytes+counter.bytes
		if counters.Last = time.Now().Unix(); counter.status >= http.StatusBadRequest {
			counters.Errors++
		}
	})
	server.respond(counter, request, site, host)
}

func (server *Server) respond(writer http.ResponseWriter, request *http.Request,
	site config.Static, host string) {
	file, found := FindFile(site, request.URL.Path)
	if !found {
		http.NotFound(writer, request)
		return
	}
	body, err := server.Open(file.Hash)
	if err != nil {
		if server.logf != nil {
			server.logf("static site '%v': body of '%v' is missing: %v", host, file.Path, err)
		}
		http.Error(writer, "File body is missing", http.StatusInternalServerError)
		return
	}
	defer body.Close()
	if file.Type != "" {
		writer.Header().Set("Content-Type", file.Type)
	} else if kind := mime.TypeByExtension(path.Ext(file.Path)); kind != "" {
		writer.Header().Set("Content-Type", kind)
	}
	if file.Status == http.StatusOK {
		http.ServeContent(writer, request, "", time.Time{}, body)
		return
	}
	writer.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	writer.WriteHeader(file.Status)
	if request.Method != http.MethodHead {
		io.Copy(writer, body)
	}
}

// NOTE: The exact name wins, then the nearest wildcard ("*.a.example" before "*.example"),
// then "*".
func FindSite(statics []config.Static, host string) (config.Static, bool) {
	candidates := []string{host}
	for name := host; ; {
		_, parent, found := strings.Cut(name, ".")
		if !found {
			break
		}
		candidates, name = append(candidates, "*."+parent), parent
	}
	for _, candidate := range append(candidates, config.StaticAnyHost) {
		for _, static := range statics {
			if slices.Contains(static.Hosts, candidate) {
				return static, true
			}
		}
	}
	return config.Static{}, false
}

// NOTE: A folder answers with its index.html, with or without the trailing slash; "*" answers
// what is left, a page of a single-page application or a stub for any path.
func FindFile(site config.Static, name string) (config.StaticFile, bool) {
	name = config.NormalizeStaticPath(cmpName(name, "/"))
	candidates := []string{name}
	if strings.HasSuffix(name, "/") {
		candidates = append(candidates, name+"index.html")
	} else {
		candidates = append(candidates, name+"/", name+"/index.html")
	}
	for _, candidate := range append(candidates, config.StaticAnyPath) {
		for _, file := range site.Files {
			if file.Path == candidate {
				return file, true
			}
		}
	}
	return config.StaticFile{}, false
}

func (writer *countingWriter) WriteHeader(status int) {
	writer.status = status
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *countingWriter) Write(buffer []byte) (int, error) {
	count, err := writer.ResponseWriter.Write(buffer)
	writer.bytes += int64(count)
	return count, err
}

func (conn *tunnelConn) Read(buffer []byte) (int, error) {
	return conn.reader.Read(buffer)
}

func (queue *connQueue) Push(conn net.Conn) {
	select {
	case queue.conns <- conn:
	case <-queue.closed:
		conn.Close()
	}
}

func (queue *connQueue) Accept() (net.Conn, error) {
	select {
	case conn := <-queue.conns:
		return conn, nil
	case <-queue.closed:
		return nil, net.ErrClosed
	}
}

func (queue *connQueue) Close() error {
	queue.once.Do(func() { close(queue.closed) })
	return nil
}

func (queue *connQueue) Addr() net.Addr {
	return queue.addr
}
