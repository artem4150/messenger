package main

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/httputil"
	"github.com/example/messenger/pkg/logger"
	"github.com/example/messenger/pkg/tracing"
	aipb "github.com/example/messenger/proto/ai"
	authpb "github.com/example/messenger/proto/auth"
	callpb "github.com/example/messenger/proto/call"
	chatpb "github.com/example/messenger/proto/chat"
	commonpb "github.com/example/messenger/proto/common"
	contactspb "github.com/example/messenger/proto/contacts"
)

type gatewayConfig struct {
	config.Base
	AuthAddr        string `env:"AUTH_GRPC_ADDR" envDefault:"auth:9090"`
	ChatAddr        string `env:"CHAT_GRPC_ADDR" envDefault:"chat:9090"`
	CallAddr        string `env:"CALL_GRPC_ADDR" envDefault:"call:9090"`
	AIAddr          string `env:"AI_GRPC_ADDR" envDefault:"ai:9090"`
	ContactsAddr    string `env:"CONTACTS_GRPC_ADDR" envDefault:"contacts:9090"`
	VAPIDPublicKey  string `env:"VAPID_PUBLIC_KEY" envDefault:""`
	VAPIDPrivateKey string `env:"VAPID_PRIVATE_KEY" envDefault:""`
	VAPIDSubject    string `env:"VAPID_SUBJECT" envDefault:"mailto:admin@example.com"`
	MinioEnabled    bool   `env:"MINIO_ENABLED" envDefault:"false"`
	MinioAccessKey  string `env:"MINIO_ACCESS_KEY" envDefault:"minioadmin"`
	MinioSecretKey  string `env:"MINIO_SECRET_KEY" envDefault:"minioadmin"`
	MinioBucket     string `env:"MINIO_BUCKET" envDefault:"messenger"`
	MinioUseSSL     bool   `env:"MINIO_USE_SSL" envDefault:"false"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type smartReplyRequest struct {
	ChatID string `json:"chatId"`
	Tone   string `json:"tone"`
}

type callSummaryRequest struct {
	Notes    string `json:"notes"`
	Language string `json:"language"`
}

type aiChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatRequest struct {
	Messages []aiChatMessage `json:"messages"`
}

type aiChatSummaryRequest struct {
	ChatID string `json:"chatId"`
}

type callSummaryStoreRequest struct {
	RoomID  string   `json:"roomId"`
	Summary []string `json:"summary"`
	Todos   []struct {
		Text     string `json:"text"`
		Owner    string `json:"owner"`
		Priority string `json:"priority"`
	} `json:"todos"`
}

type saveSummaryRequest struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

type userSummaryResponse struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	CreatedAt int64  `json:"created_at"`
}

type contactRequest struct {
	UserID string `json:"userId"`
}

type createChatRequest struct {
	MemberIDs      []string `json:"memberIds"`
	MemberIDsSnake []string `json:"member_ids"`
	Title          string   `json:"title"`
	Type           string   `json:"type"`
}

type chatMemberRequest struct {
	ChatID string `json:"chatId"`
	UserID string `json:"userId"`
}

type sendMessageRequest struct {
	Text            string `json:"text"`
	Kind            string `json:"kind"`
	MediaURL        string `json:"mediaUrl"`
	ClientMessageID string `json:"clientMessageId"`
}

type chatReadRequest struct {
	ChatID string `json:"chatId"`
	ReadAt int64  `json:"readAt"`
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

type authInfo struct {
	UserID string
	Claims map[string]string
}

type authKey struct{}

func main() {
	cfg, err := config.Load[gatewayConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("gateway")
	if err != nil {
		panic(err)
	}
	defer log.Sync()

	authConn, err := grpc.NewClient(cfg.AuthAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer authConn.Close()
	authClient := authpb.NewAuthServiceClient(authConn)

	chatConn, err := grpc.NewClient(cfg.ChatAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer chatConn.Close()
	chatClient := chatpb.NewChatServiceClient(chatConn)

	callConn, err := grpc.NewClient(cfg.CallAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer callConn.Close()
	callClient := callpb.NewCallServiceClient(callConn)

	aiConn, err := grpc.NewClient(cfg.AIAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer aiConn.Close()
	aiClient := aipb.NewAIServiceClient(aiConn)

	contactsConn, err := grpc.NewClient(cfg.ContactsAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer contactsConn.Close()
	contactsClient := contactspb.NewContactsServiceClient(contactsConn)

	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		panic(err)
	}
	defer nc.Close()

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer redisClient.Close()

	svc := &gatewayService{
		auth:     authClient,
		chat:     chatClient,
		call:     callClient,
		ai:       aiClient,
		contacts: contactsClient,
		log:      log,
		nats:     nc,
		members:  newMemberCache(30 * time.Second),
		rooms:    newMemberCache(5 * time.Second),
		roomMeta: newRoomMetaCache(2 * time.Hour),
		hub:      newWSHub(),
		presence: newPresenceStore(redisClient, 30*time.Second),
		redis:    redisClient,
	}
	svc.media = newMediaStore(cfg, log)
	svc.push = newPushService(pushConfig{
		PublicKey:  cfg.VAPIDPublicKey,
		PrivateKey: cfg.VAPIDPrivateKey,
		Subject:    cfg.VAPIDSubject,
	}, redisClient, log)
	svc.subscribeEvents()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", svc.handleHealth)
	mux.HandleFunc("/api/auth/register", svc.handleRegister)
	mux.HandleFunc("/api/auth/login", svc.handleLogin)
	mux.HandleFunc("/api/auth/refresh", svc.handleRefresh)
	mux.Handle("/api/me", svc.authMiddleware(http.HandlerFunc(svc.handleMe)))
	mux.Handle("/api/ai/smart-reply", svc.authMiddleware(http.HandlerFunc(svc.handleSmartReply)))
	mux.Handle("/api/ai/translate", svc.authMiddleware(http.HandlerFunc(svc.handleTranslate)))
	mux.Handle("/api/ai/call-summary", svc.authMiddleware(http.HandlerFunc(svc.handleCallSummary)))
	mux.Handle("/api/ai/chat", svc.authMiddleware(http.HandlerFunc(svc.handleAIChat)))
	mux.Handle("/api/ai/chat-summary", svc.authMiddleware(http.HandlerFunc(svc.handleAIChatSummary)))
	mux.Handle("/api/profile/summaries", svc.authMiddleware(http.HandlerFunc(svc.handleSummaries)))
	mux.Handle("/api/call/summary", svc.authMiddleware(http.HandlerFunc(svc.handleCallSummaryStore)))
	mux.Handle("/api/calls", svc.authMiddleware(http.HandlerFunc(svc.handleCalls)))
	mux.Handle("/api/contacts", svc.authMiddleware(http.HandlerFunc(svc.handleContacts)))
	mux.Handle("/api/contacts/add", svc.authMiddleware(http.HandlerFunc(svc.handleContactAdd)))
	mux.Handle("/api/contacts/remove", svc.authMiddleware(http.HandlerFunc(svc.handleContactRemove)))
	mux.Handle("/api/contacts/block", svc.authMiddleware(http.HandlerFunc(svc.handleContactBlock)))
	mux.Handle("/api/contacts/unblock", svc.authMiddleware(http.HandlerFunc(svc.handleContactUnblock)))
	mux.Handle("/api/contacts/search", svc.authMiddleware(http.HandlerFunc(svc.handleContactSearch)))
	mux.Handle("/api/presence", svc.authMiddleware(http.HandlerFunc(svc.handlePresence)))
	mux.Handle("/api/push/public-key", svc.authMiddleware(http.HandlerFunc(svc.handlePushPublicKey)))
	mux.Handle("/api/push/subscribe", svc.authMiddleware(http.HandlerFunc(svc.handlePushSubscribe)))
	mux.Handle("/api/push/unsubscribe", svc.authMiddleware(http.HandlerFunc(svc.handlePushUnsubscribe)))
	mux.Handle("/api/chats", svc.authMiddleware(http.HandlerFunc(svc.handleChats)))
	mux.Handle("/api/chats/members", svc.authMiddleware(http.HandlerFunc(svc.handleChatMembers)))
	mux.Handle("/api/chats/messages", svc.authMiddleware(http.HandlerFunc(svc.handleChatMessages)))
	mux.Handle("/api/chats/read", svc.authMiddleware(http.HandlerFunc(svc.handleChatRead)))
	mux.Handle("/api/upload", svc.authMiddleware(http.HandlerFunc(svc.handleUpload)))
	mux.HandleFunc("/ws", svc.wsHandler())

	// Public media route (local disk and/or MinIO-backed).
	_ = os.MkdirAll("./uploads", 0755)
	mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.HandlerFunc(svc.handleUploadedFile)))

	h := httputil.CORS(httputil.RequestID(httputil.Logging(log, mux)))
	server := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: h, ReadHeaderTimeout: 5 * time.Second}

	log.Info("gateway started", zap.String("http_port", cfg.HTTPPort))

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("http_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down gateway...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown_error", zap.Error(err))
	}
	log.Info("gateway stopped")
}

type gatewayService struct {
	auth     authpb.AuthServiceClient
	chat     chatpb.ChatServiceClient
	call     callpb.CallServiceClient
	ai       aipb.AIServiceClient
	contacts contactspb.ContactsServiceClient
	log      *zap.Logger
	nats     *nats.Conn
	members  *memberCache
	rooms    *memberCache
	roomMeta *roomMetaCache
	hub      wsBroadcaster
	presence *presenceStore
	redis    *redis.Client
	push     *pushService
	media    *mediaStore
}

func (s *gatewayService) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *gatewayService) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		return
	}

	err := r.ParseMultipartForm(50 << 20) // 50MB max memory
	if err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "bad_request", "File too large or invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "bad_request", "Missing 'file' field")
		return
	}
	defer file.Close()

	ext := filepath.Ext(header.Filename)
	if ext == "" {
		ext = ".bin"
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = mime.TypeByExtension(ext)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	filename := uuid.New().String() + ext
	if s.media != nil && s.media.Enabled() {
		if err := s.media.Put(r.Context(), filename, file, header.Size, contentType); err != nil {
			s.log.Error("minio_upload_failed", zap.Error(err), zap.String("key", filename))
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", "Failed to save file")
			return
		}
	} else {
		if err := os.MkdirAll("./uploads", 0755); err != nil {
			s.log.Error("failed_to_create_uploads_dir", zap.Error(err))
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", "Internal Server Error")
			return
		}
		filePath := filepath.Join("./uploads", filename)
		dst, err := os.Create(filePath)
		if err != nil {
			s.log.Error("failed_to_create_upload_file", zap.Error(err), zap.String("path", filePath))
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", "Failed to save file")
			return
		}
		defer dst.Close()
		if _, err := io.Copy(dst, file); err != nil {
			s.log.Error("failed_to_write_upload_file", zap.Error(err))
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", "Failed to write file")
			return
		}
	}

	mediaURL := "/uploads/" + filename
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"media_url": mediaURL,
		"filename":  header.Filename,
		"size":      header.Size,
	})
}

func (s *gatewayService) handleUploadedFile(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(strings.TrimSpace(r.URL.Path), "/")
	if key == "" || strings.Contains(key, "..") {
		http.NotFound(w, r)
		return
	}

	if s.media != nil && s.media.Enabled() {
		obj, info, err := s.media.Get(r.Context(), key)
		if err == nil {
			defer obj.Close()
			if info.ContentType != "" {
				w.Header().Set("Content-Type", info.ContentType)
			}
			if info.Size > 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
			}
			_, _ = io.Copy(w, obj)
			return
		}
		if err != ErrMediaNotFound {
			s.log.Warn("minio_media_read_failed", zap.Error(err), zap.String("key", key))
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", "Failed to read media")
			return
		}
	}

	filePath := filepath.Join("./uploads", key)
	if _, err := os.Stat(filePath); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (s *gatewayService) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	resp, err := s.auth.Register(ctx, &authpb.RegisterRequest{
		Email:       req.Email,
		Password:    req.Password,
		DisplayName: req.DisplayName,
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "register failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"user_id": resp.GetUserId()})
}

func (s *gatewayService) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	resp, err := s.auth.Login(ctx, &authpb.LoginRequest{Email: req.Email, Password: req.Password})
	if err != nil {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{AccessToken: resp.GetAccessToken(), RefreshToken: resp.GetRefreshToken()})
}

func (s *gatewayService) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	resp, err := s.auth.Refresh(ctx, &authpb.RefreshRequest{RefreshToken: req.RefreshToken})
	if err != nil {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "refresh failed")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{AccessToken: resp.GetAccessToken(), RefreshToken: resp.GetRefreshToken()})
}

func (s *gatewayService) handleMe(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user_id": info.UserID,
		"claims":  info.Claims,
	})
}

func (s *gatewayService) handleTranslate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req struct {
		Text   string `json:"text"`
		Target string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "text required")
		return
	}
	if strings.TrimSpace(req.Target) == "" {
		req.Target = "Russian"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	// Reuse SmartReply with a translation instruction
	aiResp, err := s.ai.SmartReply(ctx, &aipb.SmartReplyRequest{
		Text: "Translate the following text to " + req.Target + ". Return ONLY the translated text with no explanation:\n" + req.Text,
		Tone: "neutral",
	})
	if err != nil || len(aiResp.GetVariants()) == 0 {
		writeError(w, r.Context(), http.StatusInternalServerError, "ai_error", "translation failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"translation": aiResp.GetVariants()[0]})
}

func (s *gatewayService) handleSmartReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	var req smartReplyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if req.ChatID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId required")
		return
	}
	if !s.allowSmartReply(r.Context(), info.UserID) {
		writeError(w, r.Context(), http.StatusTooManyRequests, "rate_limited", "rate limit exceeded")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)
	msgResp, err := s.chat.ListMessages(ctx, &chatpb.ListMessagesRequest{
		ChatId: req.ChatID,
		Pagination: &commonpb.Pagination{
			Limit: 10,
		},
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusForbidden, "forbidden", "not a chat member")
		return
	}

	aiResp, err := s.ai.SmartReply(ctx, &aipb.SmartReplyRequest{
		Tone:    req.Tone,
		Context: msgResp.GetMessages(),
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable {
			writeError(w, r.Context(), http.StatusServiceUnavailable, "ai_unavailable", "ai service unavailable")
			return
		}
		writeError(w, r.Context(), http.StatusInternalServerError, "ai_error", "smart reply failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"replies": aiResp.GetVariants()})
}

func (s *gatewayService) handleCallSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req callSummaryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if strings.TrimSpace(req.Notes) == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "notes required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	resp, err := s.ai.CallSummary(ctx, &aipb.CallSummaryRequest{
		Notes:    req.Notes,
		Language: req.Language,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable {
			writeError(w, r.Context(), http.StatusServiceUnavailable, "ai_unavailable", "ai service unavailable")
			return
		}
		writeError(w, r.Context(), http.StatusInternalServerError, "ai_error", "call summary failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *gatewayService) handleCallSummaryStore(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	switch r.Method {
	case http.MethodPost:
		var req callSummaryStoreRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
			return
		}
		if req.RoomID == "" {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "roomId required")
			return
		}
		todos := make([]*aipb.TodoItem, 0, len(req.Todos))
		for _, item := range req.Todos {
			todos = append(todos, &aipb.TodoItem{
				Text:     item.Text,
				Owner:    item.Owner,
				Priority: item.Priority,
			})
		}
		_, err := s.call.SaveSummary(ctx, &callpb.SaveSummaryRequest{
			RoomId:  req.RoomID,
			Summary: req.Summary,
			Todos:   todos,
		})
		if err != nil {
			if st, ok := status.FromError(err); ok && st.Code() == codes.PermissionDenied {
				writeError(w, r.Context(), http.StatusForbidden, "forbidden", "not a participant")
				return
			}
			writeError(w, r.Context(), http.StatusInternalServerError, "call_error", "save summary failed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodGet:
		roomID := r.URL.Query().Get("roomId")
		if roomID == "" {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "roomId required")
			return
		}
		resp, err := s.call.GetSummary(ctx, &callpb.GetSummaryRequest{RoomId: roomID})
		if err != nil {
			if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
				writeError(w, r.Context(), http.StatusNotFound, "not_found", "summary not found")
				return
			}
			writeError(w, r.Context(), http.StatusInternalServerError, "call_error", "get summary failed")
			return
		}
		writeJSON(w, http.StatusOK, resp)
	default:
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (s *gatewayService) handleCalls(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	cursor := r.URL.Query().Get("cursor")
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	resp, err := s.call.ListHistory(ctx, &callpb.ListHistoryRequest{
		Pagination: &commonpb.Pagination{Limit: int32(limit), Cursor: cursor},
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "call_error", "list calls failed")
		return
	}
	calls := make([]map[string]interface{}, 0, len(resp.GetCalls()))
	for _, item := range resp.GetCalls() {
		calls = append(calls, map[string]interface{}{
			"roomId":    item.GetRoomId(),
			"chatId":    item.GetChatId(),
			"createdBy": item.GetCreatedBy(),
			"createdAt": item.GetCreatedAt(),
			"endedAt":   item.GetEndedAt(),
			"status":    item.GetStatus(),
			"joined":    item.GetJoined(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"calls":      calls,
		"nextCursor": resp.GetNextCursor(),
	})
}

func (s *gatewayService) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := parseBearer(r.Header.Get("Authorization"))
		if token == "" {
			writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing token")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		resp, err := s.auth.Validate(ctx, &authpb.ValidateRequest{AccessToken: token})
		if err != nil {
			writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}
		info := authInfo{UserID: resp.GetUserId(), Claims: resp.GetClaims()}
		ctx = context.WithValue(r.Context(), authKey{}, info)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *gatewayService) handleContacts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	cursor := r.URL.Query().Get("cursor")

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)
	resp, err := s.contacts.ListContacts(ctx, &contactspb.ListContactsRequest{
		Pagination: &commonpb.Pagination{Limit: int32(limit), Cursor: cursor},
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "contacts_error", "list contacts failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *gatewayService) handleContactSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	query := r.URL.Query().Get("query")
	if strings.TrimSpace(query) == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "query required")
		return
	}
	limit := parseInt(r.URL.Query().Get("limit"), 50)
	cursor := r.URL.Query().Get("cursor")

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)
	resp, err := s.contacts.SearchUsers(ctx, &contactspb.SearchUsersRequest{
		Query:      query,
		Pagination: &commonpb.Pagination{Limit: int32(limit), Cursor: cursor},
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "contacts_error", "search failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *gatewayService) handlePresence(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("userIds"))
	if raw == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"statuses": []interface{}{}})
		return
	}
	ids := splitUnique(raw)
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{"statuses": []interface{}{}})
		return
	}
	statuses := make([]map[string]interface{}, 0, len(ids))
	if s.redis == nil {
		for _, id := range ids {
			statuses = append(statuses, map[string]interface{}{"userId": id, "status": "offline"})
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"statuses": statuses})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, presenceKeyPrefix+id)
	}
	values, err := s.redis.MGet(ctx, keys...).Result()
	if err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "presence_error", "presence lookup failed")
		return
	}
	for i, id := range ids {
		entry := map[string]interface{}{"userId": id, "status": "offline"}
		if values[i] != nil {
			entry["status"] = "online"
			if val, ok := values[i].(string); ok && val != "online" {
				// stored as unix timestamp string
				if ts, err := strconv.ParseInt(val, 10, 64); err == nil {
					entry["last_seen"] = ts
				}
			}
		}
		statuses = append(statuses, entry)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"statuses": statuses})
}

func (s *gatewayService) handlePushPublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if s.push == nil || s.push.publicKey() == "" {
		writeError(w, r.Context(), http.StatusServiceUnavailable, "push_disabled", "push not configured")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": s.push.publicKey()})
}

func (s *gatewayService) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if s.push == nil {
		writeError(w, r.Context(), http.StatusServiceUnavailable, "push_disabled", "push not configured")
		return
	}
	var sub pushSubscription
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if strings.TrimSpace(sub.Endpoint) == "" || sub.Keys.P256dh == "" || sub.Keys.Auth == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid subscription")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.push.addSubscription(ctx, info.UserID, sub); err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "push_error", "subscribe failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *gatewayService) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if s.push == nil {
		writeError(w, r.Context(), http.StatusServiceUnavailable, "push_disabled", "push not configured")
		return
	}
	var sub pushSubscription
	if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if strings.TrimSpace(sub.Endpoint) == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid subscription")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.push.removeSubscription(ctx, info.UserID, sub); err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "push_error", "unsubscribe failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *gatewayService) handleContactAdd(w http.ResponseWriter, r *http.Request) {
	s.handleContactWrite(w, r, "add")
}

func (s *gatewayService) handleContactRemove(w http.ResponseWriter, r *http.Request) {
	s.handleContactWrite(w, r, "remove")
}

func (s *gatewayService) handleContactBlock(w http.ResponseWriter, r *http.Request) {
	s.handleContactWrite(w, r, "block")
}

func (s *gatewayService) handleContactUnblock(w http.ResponseWriter, r *http.Request) {
	s.handleContactWrite(w, r, "unblock")
}

func (s *gatewayService) handleContactWrite(w http.ResponseWriter, r *http.Request, action string) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	var req contactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if req.UserID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "userId required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	var err error
	switch action {
	case "add":
		_, err = s.contacts.AddContact(ctx, &contactspb.AddContactRequest{ContactId: req.UserID})
	case "remove":
		_, err = s.contacts.RemoveContact(ctx, &contactspb.RemoveContactRequest{ContactId: req.UserID})
	case "block":
		_, err = s.contacts.BlockUser(ctx, &contactspb.BlockUserRequest{UserId: req.UserID})
	case "unblock":
		_, err = s.contacts.UnblockUser(ctx, &contactspb.UnblockUserRequest{UserId: req.UserID})
	default:
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid action")
		return
	}
	if err != nil {
		writeError(w, r.Context(), http.StatusInternalServerError, "contacts_error", "contacts update failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *gatewayService) handleChats(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	switch r.Method {
	case http.MethodGet:
		limit := parseInt(r.URL.Query().Get("limit"), 50)
		cursor := r.URL.Query().Get("cursor")
		resp, err := s.chat.ListChats(ctx, &chatpb.ListChatsRequest{
			Pagination: &commonpb.Pagination{Limit: int32(limit), Cursor: cursor},
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "list chats failed")
			return
		}
		chats := make([]map[string]interface{}, 0, len(resp.GetChats()))
		for _, chat := range resp.GetChats() {
			chats = append(chats, map[string]interface{}{
				"id":        chat.GetId(),
				"type":      chat.GetType().String(),
				"title":     chat.GetTitle(),
				"createdBy": chat.GetCreatedBy(),
				"createdAt": chat.GetCreatedAt(),
				"members":   mapChatMembers(chat.GetMembers()),
			})
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"chats":      chats,
			"nextCursor": resp.GetNextCursor(),
		})
	case http.MethodPost:
		var req createChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
			return
		}
		memberIDs := req.MemberIDs
		if len(memberIDs) == 0 {
			memberIDs = req.MemberIDsSnake
		}
		chatType := commonpb.ChatType_CHAT_TYPE_GROUP
		switch strings.ToLower(strings.TrimSpace(req.Type)) {
		case "direct":
			chatType = commonpb.ChatType_CHAT_TYPE_DIRECT
		case "chat_type_direct":
			chatType = commonpb.ChatType_CHAT_TYPE_DIRECT
		case "group", "", "chat_type_group":
			chatType = commonpb.ChatType_CHAT_TYPE_GROUP
		default:
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid chat type")
			return
		}
		resp, err := s.chat.CreateChat(ctx, &chatpb.CreateChatRequest{
			Type:      chatType,
			Title:     req.Title,
			MemberIds: memberIDs,
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "create chat failed")
			return
		}
		chat := resp.GetChat()
		chatPayload := map[string]interface{}{
			"id":        chat.GetId(),
			"type":      chat.GetType().String(),
			"title":     chat.GetTitle(),
			"createdBy": chat.GetCreatedBy(),
			"createdAt": chat.GetCreatedAt(),
			"members":   mapChatMembers(chat.GetMembers()),
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"id":        chatPayload["id"],
			"type":      chatPayload["type"],
			"title":     chatPayload["title"],
			"createdBy": chatPayload["createdBy"],
			"createdAt": chatPayload["createdAt"],
			"members":   chatPayload["members"],
			"chat":      chatPayload,
		})
	case http.MethodDelete:
		chatID := r.URL.Query().Get("chatId")
		if chatID == "" {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId required")
			return
		}
		_, err := s.chat.RemoveMember(ctx, &chatpb.RemoveMemberRequest{
			ChatId: chatID,
			UserId: info.UserID,
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "delete chat failed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (s *gatewayService) handleChatMessages(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	chatID := r.URL.Query().Get("chatId")
	if chatID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	switch r.Method {
	case http.MethodGet:
		limit := parseInt(r.URL.Query().Get("limit"), 50)
		cursor := r.URL.Query().Get("cursor")
		resp, err := s.chat.ListMessages(ctx, &chatpb.ListMessagesRequest{
			ChatId:     chatID,
			Pagination: &commonpb.Pagination{Limit: int32(limit), Cursor: cursor},
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "list messages failed")
			return
		}
		msgs := make([]map[string]interface{}, 0, len(resp.GetMessages()))
		for _, msg := range resp.GetMessages() {
			msgs = append(msgs, map[string]interface{}{
				"id":        msg.GetId(),
				"chatId":    msg.GetChatId(),
				"senderId":  msg.GetSenderId(),
				"kind":      msg.GetKind().String(),
				"text":      msg.GetText(),
				"mediaUrl":  msg.GetMediaUrl(),
				"createdAt": msg.GetCreatedAt(),
				"read":      msg.GetRead(),
			})
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"messages":   msgs,
			"nextCursor": resp.GetNextCursor(),
		})
	case http.MethodPost:
		var req sendMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
			return
		}
		kind := commonpb.MessageKind_MESSAGE_KIND_TEXT
		if strings.ToLower(strings.TrimSpace(req.Kind)) == "voice" {
			kind = commonpb.MessageKind_MESSAGE_KIND_VOICE
		}
		resp, err := s.chat.SendMessage(ctx, &chatpb.SendMessageRequest{
			ChatId:          chatID,
			Kind:            kind,
			Text:            req.Text,
			MediaUrl:        req.MediaURL,
			ClientMessageId: req.ClientMessageID,
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "send message failed")
			return
		}
		msg := resp.GetMessage()
		if msg == nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "empty message response")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"id":              msg.GetId(),
			"chatId":          msg.GetChatId(),
			"senderId":        msg.GetSenderId(),
			"kind":            msg.GetKind().String(),
			"text":            msg.GetText(),
			"mediaUrl":        msg.GetMediaUrl(),
			"createdAt":       msg.GetCreatedAt(),
			"clientMessageId": msg.GetClientMessageId(),
			"read":            msg.GetRead(),
		})
	default:
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (s *gatewayService) handleChatMembers(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	var req chatMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if req.ChatID == "" || req.UserID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId and userId required")
		return
	}

	switch r.Method {
	case http.MethodPost:
		if _, err := s.chat.AddMember(ctx, &chatpb.AddMemberRequest{ChatId: req.ChatID, UserId: req.UserID}); err != nil {
			if st, ok := status.FromError(err); ok && st.Code() == codes.PermissionDenied {
				writeError(w, r.Context(), http.StatusForbidden, "forbidden", "insufficient role")
				return
			}
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "add member failed")
			return
		}
		s.members.Delete(req.ChatID)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		if _, err := s.chat.RemoveMember(ctx, &chatpb.RemoveMemberRequest{ChatId: req.ChatID, UserId: req.UserID}); err != nil {
			if st, ok := status.FromError(err); ok && st.Code() == codes.PermissionDenied {
				writeError(w, r.Context(), http.StatusForbidden, "forbidden", "insufficient role")
				return
			}
			writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "remove member failed")
			return
		}
		s.members.Delete(req.ChatID)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (s *gatewayService) handleChatRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}
	var req chatReadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if req.ChatID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId required")
		return
	}
	if req.ReadAt <= 0 {
		req.ReadAt = time.Now().Unix()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)
	_, err := s.chat.MarkRead(ctx, &chatpb.MarkReadRequest{
		ChatId: req.ChatID,
		ReadAt: req.ReadAt,
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.PermissionDenied {
			writeError(w, r.Context(), http.StatusForbidden, "forbidden", "not a member")
			return
		}
		writeError(w, r.Context(), http.StatusInternalServerError, "chat_error", "mark read failed")
		return
	}
	members, err := s.members.GetOrFetch(req.ChatID, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = withServiceAuth(ctx)
		resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: req.ChatID})
		if err != nil {
			return nil, err
		}
		return resp.GetUserIds(), nil
	})
	if err == nil {
		payload := map[string]interface{}{
			"type":   "message.read",
			"chatId": req.ChatID,
			"userId": info.UserID,
			"readAt": req.ReadAt,
		}
		for _, member := range members {
			if member == info.UserID {
				continue
			}
			s.hub.Broadcast(member, payload)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "readAt": req.ReadAt})
}

func mapChatMembers(members []*commonpb.ChatMember) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(members))
	for _, member := range members {
		result = append(result, map[string]interface{}{
			"userId":   member.GetUser().GetId(),
			"role":     member.GetRole().String(),
			"joinedAt": member.GetJoinedAt(),
		})
	}
	return result
}

func authFromContext(ctx context.Context) (authInfo, bool) {
	v := ctx.Value(authKey{})
	info, ok := v.(authInfo)
	return info, ok
}

func (s *gatewayService) wsHandler() http.HandlerFunc {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		if token == "" {
			token = tokenFromProtocol(r.Header.Get("Sec-WebSocket-Protocol"))
		}
		if token == "" {
			writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing token")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		resp, err := s.auth.Validate(ctx, &authpb.ValidateRequest{AccessToken: token})
		if err != nil {
			writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}

		rawConn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		wc := newWSConn(rawConn)

		connCtx := context.WithValue(context.Background(), authKey{}, authInfo{
			UserID: resp.GetUserId(),
			Claims: resp.GetClaims(),
		})
		s.hub.Add(resp.GetUserId(), wc)
		s.markOnline(resp.GetUserId())
		defer func() {
			s.hub.Remove(resp.GetUserId(), wc)
			s.markOffline(resp.GetUserId())
			wc.close()
			rawConn.Close()
		}()

		rawConn.SetReadLimit(64 * 1024)
		_ = rawConn.SetReadDeadline(time.Now().Add(60 * time.Second))
		rawConn.SetPongHandler(func(string) error {
			_ = rawConn.SetReadDeadline(time.Now().Add(60 * time.Second))
			return nil
		})

		hello := map[string]interface{}{
			"type":              "hello",
			"user_id":           resp.GetUserId(),
			"server_time_unix":  time.Now().Unix(),
			"reconnect_after_s": 3,
		}
		wc.send <- hello

		for {
			mt, msg, err := rawConn.ReadMessage()
			if err != nil {
				return
			}
			info, _ := authFromContext(connCtx)
			s.log.Info("ws_message",
				zap.Int("type", mt),
				zap.ByteString("payload", msg),
				zap.String("user_id", info.UserID),
			)
			if mt == websocket.TextMessage {
				if err := s.handleClientMessage(connCtx, msg); err != nil {
					wc.send <- errorResponse{
						Code:    "invalid_message",
						Message: err.Error(),
						TraceID: tracing.TraceIDFromContext(connCtx),
					}
				}
				continue
			}
		}
	}
}

func parseBearer(value string) string {
	if value == "" {
		return ""
	}
	parts := strings.SplitN(value, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, ctx context.Context, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Code:    code,
		Message: message,
		TraceID: tracing.TraceIDFromContext(ctx),
	})
}

func (s *gatewayService) allowSmartReply(ctx context.Context, userID string) bool {
	if s.redis == nil || userID == "" {
		return true
	}
	key := "rate:ai:smart_reply:" + userID
	count, err := s.redis.Incr(ctx, key).Result()
	if err != nil {
		return true
	}
	if count == 1 {
		_ = s.redis.Expire(ctx, key, time.Hour).Err()
	}
	return count <= 30
}

func parseInt(raw string, def int) int {
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return def
	}
	const maxLimit = 100
	if v > maxLimit {
		return maxLimit
	}
	return v
}

func splitUnique(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

func tokenFromProtocol(value string) string {
	if value == "" {
		return ""
	}
	parts := strings.Split(value, ",")
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(item), "token=") {
			return strings.TrimSpace(item[6:])
		}
	}
	return ""
}

func (s *gatewayService) subscribeEvents() {
	if s.nats == nil {
		return
	}
	_, err := s.nats.Subscribe("chat.message.created", func(msg *nats.Msg) {
		s.handleChatMessageEvent(msg.Data)
	})
	if err != nil {
		s.log.Error("nats_subscribe_failed", zap.Error(err))
	}
}

type chatMessageEvent struct {
	ChatID          string `json:"chat_id"`
	MessageID       string `json:"message_id"`
	SenderID        string `json:"sender_id"`
	CreatedAt       int64  `json:"created_at"`
	Text            string `json:"text"`
	Kind            string `json:"kind"`
	MediaURL        string `json:"media_url"`
	ClientMessageID string `json:"client_message_id"`
}

func (s *gatewayService) handleChatMessageEvent(data []byte) {
	var ev chatMessageEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		s.log.Warn("event_decode_failed", zap.Error(err))
		return
	}
	if ev.ChatID == "" || ev.MessageID == "" {
		return
	}
	members, err := s.members.GetOrFetch(ev.ChatID, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs(
			"x-user-id", "gateway",
			"x-role", "service",
		))
		resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: ev.ChatID})
		if err != nil {
			return nil, err
		}
		return resp.GetUserIds(), nil
	})
	if err != nil || len(members) == 0 {
		return
	}
	payload := map[string]interface{}{
		"type":              "chat.message.created",
		"chat_id":           ev.ChatID,
		"message_id":        ev.MessageID,
		"sender_id":         ev.SenderID,
		"created_at":        ev.CreatedAt,
		"text":              ev.Text,
		"kind":              ev.Kind,
		"media_url":         ev.MediaURL,
		"client_message_id": ev.ClientMessageID,
	}
	for _, userID := range members {
		s.hub.Broadcast(userID, payload)
	}
	if s.push != nil {
		go s.push.notifyChatMembers(context.Background(), members, ev.SenderID, ev.ChatID, ev.MessageID, ev.Text, s.redis)
	}
}

type wsConn struct {
	conn   *websocket.Conn
	send   chan interface{}
	done   chan struct{}
	closed chan struct{}
}

const wsSendBufSize = 64

func newWSConn(conn *websocket.Conn) *wsConn {
	wc := &wsConn{
		conn:   conn,
		send:   make(chan interface{}, wsSendBufSize),
		done:   make(chan struct{}),
		closed: make(chan struct{}),
	}
	go wc.writePump()
	return wc
}

func (wc *wsConn) writePump() {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	defer close(wc.closed)
	for {
		select {
		case msg, ok := <-wc.send:
			if !ok {
				return
			}
			_ = wc.conn.WriteJSON(msg)
		case <-ticker.C:
			_ = wc.conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(5*time.Second))
		case <-wc.done:
			return
		}
	}
}

func (wc *wsConn) close() {
	close(wc.done)
	<-wc.closed
	close(wc.send)
}

type wsHub struct {
	mu    sync.RWMutex
	conns map[string]map[*wsConn]struct{}
}

type wsBroadcaster interface {
	Add(userID string, conn *wsConn)
	Remove(userID string, conn *wsConn)
	Broadcast(userID string, payload interface{})
	BroadcastAll(payload interface{})
}

func newWSHub() *wsHub {
	return &wsHub{conns: make(map[string]map[*wsConn]struct{})}
}

func (h *wsHub) Add(userID string, conn *wsConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[userID] == nil {
		h.conns[userID] = make(map[*wsConn]struct{})
	}
	h.conns[userID][conn] = struct{}{}
}

func (h *wsHub) Remove(userID string, conn *wsConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[userID] == nil {
		return
	}
	delete(h.conns[userID], conn)
	if len(h.conns[userID]) == 0 {
		delete(h.conns, userID)
	}
}

func (h *wsHub) Broadcast(userID string, payload interface{}) {
	h.mu.RLock()
	conns := h.conns[userID]
	h.mu.RUnlock()
	if len(conns) == 0 {
		return
	}
	for wc := range conns {
		select {
		case wc.send <- payload:
		default:
			// drop message if buffer full вЂ” backpressure
		}
	}
}

func (h *wsHub) BroadcastAll(payload interface{}) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, conns := range h.conns {
		for wc := range conns {
			select {
			case wc.send <- payload:
			default:
			}
		}
	}
}

type cacheEntry struct {
	members []string
	expires time.Time
}

type memberCache struct {
	mu    sync.Mutex
	ttl   time.Duration
	items map[string]cacheEntry
}

type roomMetaEntry struct {
	chatID  string
	expires time.Time
}

type roomMetaCache struct {
	mu    sync.Mutex
	ttl   time.Duration
	items map[string]roomMetaEntry
}

func newMemberCache(ttl time.Duration) *memberCache {
	return &memberCache{ttl: ttl, items: make(map[string]cacheEntry)}
}

func newRoomMetaCache(ttl time.Duration) *roomMetaCache {
	return &roomMetaCache{ttl: ttl, items: make(map[string]roomMetaEntry)}
}

func (c *memberCache) Set(chatID string, members []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[chatID] = cacheEntry{members: members, expires: time.Now().Add(c.ttl)}
}

func (c *memberCache) GetOrFetch(chatID string, fetch func() ([]string, error)) ([]string, error) {
	now := time.Now()
	c.mu.Lock()
	entry, ok := c.items[chatID]
	if ok && now.Before(entry.expires) {
		members := entry.members
		c.mu.Unlock()
		return members, nil
	}
	c.mu.Unlock()

	members, err := fetch()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.items[chatID] = cacheEntry{members: members, expires: now.Add(c.ttl)}
	c.mu.Unlock()
	return members, nil
}

func (c *memberCache) Delete(chatID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, chatID)
}

func (c *roomMetaCache) Set(roomID, chatID string) {
	if roomID == "" || chatID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[roomID] = roomMetaEntry{chatID: chatID, expires: time.Now().Add(c.ttl)}
}

func (c *roomMetaCache) Get(roomID string) string {
	if roomID == "" {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[roomID]
	if !ok || time.Now().After(entry.expires) {
		delete(c.items, roomID)
		return ""
	}
	return entry.chatID
}

func (c *roomMetaCache) Delete(roomID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, roomID)
}

// в”Ђв”Ђв”Ђ AI Chat Handler в”Ђв”Ђв”Ђ

func (s *gatewayService) handleAIChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}

	var req aiChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if len(req.Messages) == 0 {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "messages required")
		return
	}

	// Rate limit: 20 requests per minute
	if s.redis != nil {
		key := "rate:ai:chat:" + info.UserID
		count, _ := s.redis.Incr(r.Context(), key).Result()
		if count == 1 {
			s.redis.Expire(r.Context(), key, 60*time.Second)
		}
		if count > 20 {
			writeError(w, r.Context(), http.StatusTooManyRequests, "rate_limited", "rate limit exceeded")
			return
		}
	}

	// Use SmartReply with conversation context
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	// Build context messages for AI
	var contextMsgs []*commonpb.Message
	for i, m := range req.Messages {
		if i >= 20 {
			break
		}
		senderID := "user"
		if m.Role == "assistant" {
			senderID = "assistant"
		}
		contextMsgs = append(contextMsgs, &commonpb.Message{
			SenderId: senderID,
			Text:     m.Content,
		})
	}

	lastMsg := req.Messages[len(req.Messages)-1].Content
	if actionResp, handled := s.tryHandleAssistantAction(ctx, info.UserID, lastMsg); handled {
		writeJSON(w, http.StatusOK, actionResp)
		return
	}

	aiResp, err := s.ai.SmartReply(ctx, &aipb.SmartReplyRequest{
		Text:    lastMsg,
		Tone:    "friendly",
		Context: contextMsgs,
	})
	if err != nil {
		s.log.Error("ai_chat_failed", zap.Error(err))
		// Fallback response
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"reply": "Извините, AI-сервис временно недоступен. Попробуйте позже.",
			"model": "fallback",
		})
		return
	}

	reply := "Извините, не удалось сгенерировать ответ."
	variants := aiResp.GetVariants()
	if len(variants) > 0 {
		// Pick the longest/best reply
		reply = variants[0]
		for _, v := range variants {
			if len(v) > len(reply) {
				reply = v
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"reply": reply,
		"model": "ai",
	})
}

// в”Ђв”Ђв”Ђ AI Chat Summary Handler в”Ђв”Ђв”Ђ

func (s *gatewayService) handleAIChatSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}

	var req aiChatSummaryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
		return
	}
	if req.ChatID == "" {
		writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "chatId required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, info.UserID)

	// Fetch last 50 messages from the chat
	msgResp, err := s.chat.ListMessages(ctx, &chatpb.ListMessagesRequest{
		ChatId: req.ChatID,
		Pagination: &commonpb.Pagination{
			Limit: 50,
		},
	})
	if err != nil {
		writeError(w, r.Context(), http.StatusForbidden, "forbidden", "cannot access chat")
		return
	}

	msgs := msgResp.GetMessages()
	if len(msgs) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"summary": "РќРµС‚ СЃРѕРѕР±С‰РµРЅРёР№ РґР»СЏ РєРѕРЅСЃРїРµРєС‚РёСЂРѕРІР°РЅРёСЏ.",
		})
		return
	}

	// Build notes from messages
	var lines []string
	for _, m := range msgs {
		sender := m.GetSenderId()
		if sender == "" {
			sender = "unknown"
		}
		text := strings.TrimSpace(m.GetText())
		if text == "" {
			continue
		}
		lines = append(lines, sender+": "+text)
	}

	notes := strings.Join(lines, "\n")
	if len(notes) > 4000 {
		notes = notes[:4000]
	}

	aiResp, err := s.ai.CallSummary(ctx, &aipb.CallSummaryRequest{
		Notes:    notes,
		Language: "auto",
	})
	if err != nil {
		s.log.Error("ai_chat_summary_failed", zap.Error(err))
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"summary": "AI-СЃРµСЂРІРёСЃ РІСЂРµРјРµРЅРЅРѕ РЅРµРґРѕСЃС‚СѓРїРµРЅ.",
		})
		return
	}

	summaryText := ""
	if len(aiResp.GetSummary()) > 0 {
		summaryText = aiResp.GetSummary()[0]
	} else {
		summaryText = "РќРµ СѓРґР°Р»РѕСЃСЊ СЃРіРµРЅРµСЂРёСЂРѕРІР°С‚СЊ РєРѕРЅСЃРїРµРєС‚."
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"summary": summaryText,
	})
}

// в”Ђв”Ђв”Ђ User Summaries (Profile) Handlers в”Ђв”Ђв”Ђ

func (s *gatewayService) handleSummaries(w http.ResponseWriter, r *http.Request) {
	info, ok := authFromContext(r.Context())
	if !ok || info.UserID == "" {
		writeError(w, r.Context(), http.StatusUnauthorized, "unauthorized", "missing auth")
		return
	}

	switch r.Method {
	case http.MethodGet:
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		resp, err := s.auth.ListSummaries(ctx, &authpb.ListSummariesRequest{UserId: info.UserID})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		var list []userSummaryResponse
		for _, sm := range resp.GetSummaries() {
			list = append(list, userSummaryResponse{
				ID:        sm.GetId(),
				UserID:    sm.GetUserId(),
				Kind:      sm.GetKind(),
				Title:     sm.GetTitle(),
				Content:   sm.GetContent(),
				CreatedAt: sm.GetCreatedAt(),
			})
		}
		writeJSON(w, http.StatusOK, list)

	case http.MethodPost:
		var req saveSummaryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, r.Context(), http.StatusBadRequest, "invalid_argument", "invalid json")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		resp, err := s.auth.SaveSummary(ctx, &authpb.SaveSummaryRequest{
			UserId:  info.UserID,
			Kind:    req.Kind,
			Title:   req.Title,
			Content: req.Content,
		})
		if err != nil {
			writeError(w, r.Context(), http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		sm := resp.GetSummary()
		writeJSON(w, http.StatusOK, userSummaryResponse{
			ID:        sm.GetId(),
			UserID:    sm.GetUserId(),
			Kind:      sm.GetKind(),
			Title:     sm.GetTitle(),
			Content:   sm.GetContent(),
			CreatedAt: sm.GetCreatedAt(),
		})

	default:
		writeError(w, r.Context(), http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}
