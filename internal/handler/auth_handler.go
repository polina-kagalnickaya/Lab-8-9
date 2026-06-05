package handler

import (
    "encoding/json"
    "net/http"
    "strings"
    
    "newyear-app/internal/dto"
    "newyear-app/internal/middleware"
    "newyear-app/internal/service"
    
    "github.com/go-playground/validator/v10"
)

type AuthHandler struct {
    authService  *service.AuthService
    oauthService *service.OAuthService
    validator    *validator.Validate
}

func NewAuthHandler(authService *service.AuthService, oauthService *service.OAuthService) *AuthHandler {
    return &AuthHandler{
        authService:  authService,
        oauthService: oauthService,
        validator:    validator.New(),
    }
}

// parseRequest парсит запрос как JSON или form-urlencoded
// Добавьте этот метод в AuthHandler
func (h *AuthHandler) parseRequest(r *http.Request, target interface{}) error {
    contentType := r.Header.Get("Content-Type")
    
    if strings.Contains(contentType, "application/json") {
        return json.NewDecoder(r.Body).Decode(target)
    }
    
    // form-urlencoded
    if err := r.ParseForm(); err != nil {
        return err
    }
    
    // Конвертируем form values в map для JSON unmarshal
    data := make(map[string]interface{})
    for key, values := range r.Form {
        if len(values) > 0 {
            data[key] = values[0]
        }
    }
    
    jsonData, err := json.Marshal(data)
    if err != nil {
        return err
    }
    
    return json.Unmarshal(jsonData, target)
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
    // Проверяем метод
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var req dto.RegisterRequest
    if err := h.parseRequest(r, &req); err != nil {
        http.Error(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
        return
    }
    
    if err := h.validator.Struct(req); err != nil {
        // Если запрос пришел из HTML формы, возвращаем редирект с ошибкой
        if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
            http.Redirect(w, r, "/register?error="+err.Error(), http.StatusFound)
            return
        }
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    user, err := h.authService.Register(req)
    if err != nil {
        // Если запрос пришел из HTML формы, возвращаем редирект с ошибкой
        if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
            http.Redirect(w, r, "/register?error="+err.Error(), http.StatusFound)
            return
        }
        http.Error(w, err.Error(), http.StatusConflict)
        return
    }
    
    // Для JSON запросов
    if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusCreated)
        json.NewEncoder(w).Encode(user)
        return
    }
    
    // Для HTML формы - редирект на страницу входа с сообщением об успехе
    http.Redirect(w, r, "/login?message=Регистрация прошла успешно! Войдите в аккаунт.", http.StatusFound)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var req dto.LoginRequest
    if err := h.parseRequest(r, &req); err != nil {
        if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
            http.Redirect(w, r, "/login?error=Неверный запрос", http.StatusFound)
            return
        }
        http.Error(w, "Invalid request", http.StatusBadRequest)
        return
    }
    
    if err := h.validator.Struct(req); err != nil {
        if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
            http.Redirect(w, r, "/login?error="+err.Error(), http.StatusFound)
            return
        }
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    accessToken, refreshToken, user, err := h.authService.Login(req)
    if err != nil {
        if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
            http.Redirect(w, r, "/login?error=Неверный email или пароль", http.StatusFound)
            return
        }
        http.Error(w, err.Error(), http.StatusUnauthorized)
        return
    }
    
    http.SetCookie(w, &http.Cookie{
        Name:     "access_token",
        Value:    accessToken,
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteStrictMode,
        Path:     "/",
        MaxAge:   900,
    })
    
    http.SetCookie(w, &http.Cookie{
        Name:     "refresh_token",
        Value:    refreshToken,
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteStrictMode,
        Path:     "/auth/refresh",
        MaxAge:   604800,
    })
    
    // Для JSON запросов
    if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(user)
        return
    }
    
    // Для HTML формы - редирект на главную
    http.Redirect(w, r, "/", http.StatusFound)
}

// ... остальные методы остаются без изменений ...
func (h *AuthHandler) Whoami(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    user, err := h.authService.GetUserByID(userID)
    if err != nil {
        http.Error(w, "User not found", http.StatusNotFound)
        return
    }
    
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(user)
}

func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var req dto.ForgotPasswordRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "Invalid request", http.StatusBadRequest)
        return
    }
    
    if err := h.validator.Struct(req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    if err := h.authService.ForgotPassword(req.Email); err != nil {
        w.WriteHeader(http.StatusOK)
        return
    }
    
    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(map[string]string{"message": "If email exists, reset token will be sent"})
}

func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var req dto.ResetPasswordRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "Invalid request", http.StatusBadRequest)
        return
    }
    
    if err := h.validator.Struct(req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    if err := h.authService.ResetPassword(req.Token, req.Password); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(map[string]string{"message": "Password reset successfully"})
}

func (h *AuthHandler) YandexAuth(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    state, err := h.oauthService.GenerateState()
    if err != nil {
        http.Error(w, "Failed to generate state", http.StatusInternalServerError)
        return
    }
    
    http.SetCookie(w, &http.Cookie{
        Name:     "oauth_state_yandex",
        Value:    state,
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteLaxMode,
        Path:     "/auth/oauth/yandex/callback",
        MaxAge:   300,
    })
    
    authURL := h.oauthService.GetYandexAuthURL(state)
    http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *AuthHandler) YandexCallback(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    code := r.URL.Query().Get("code")
    state := r.URL.Query().Get("state")
    
    cookie, err := r.Cookie("oauth_state_yandex")
    if err != nil {
        http.Error(w, "Invalid state", http.StatusBadRequest)
        return
    }
    
    accessToken, refreshToken, user, err := h.oauthService.HandleYandexCallback(code, state, cookie.Value)
    if err != nil {
        http.Error(w, "OAuth failed: "+err.Error(), http.StatusInternalServerError)
        return
    }
    
    _ = user
    
    http.SetCookie(w, &http.Cookie{
        Name:     "access_token",
        Value:    accessToken,
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteStrictMode,
        Path:     "/",
        MaxAge:   900,
    })
    
    http.SetCookie(w, &http.Cookie{
        Name:     "refresh_token",
        Value:    refreshToken,
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteStrictMode,
        Path:     "/auth/refresh",
        MaxAge:   604800,
    })
    
    http.SetCookie(w, &http.Cookie{
        Name:     "oauth_state_yandex",
        Value:    "",
        HttpOnly: true,
        Secure:   false,
        SameSite: http.SameSiteLaxMode,
        Path:     "/auth/oauth/yandex/callback",
        MaxAge:   -1,
    })
    
    http.Redirect(w, r, "/", http.StatusFound)
}

func (h *AuthHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodGet {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    profile, err := h.authService.GetProfile(userID)
    if err != nil {
        http.Error(w, "Failed to get profile: "+err.Error(), http.StatusInternalServerError)
        return
    }
    
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(profile)
}

func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPut && r.Method != http.MethodPatch {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    userID, ok := middleware.GetUserIDFromContext(r.Context())
    if !ok {
        http.Error(w, "Unauthorized", http.StatusUnauthorized)
        return
    }
    
    var req dto.UpdateProfileRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "Invalid request body", http.StatusBadRequest)
        return
    }
    
    if err := h.validator.Struct(req); err != nil {
        http.Error(w, "Validation error: "+err.Error(), http.StatusBadRequest)
        return
    }
    
    profile, err := h.authService.UpdateProfile(userID, req)
    if err != nil {
        http.Error(w, "Failed to update profile: "+err.Error(), http.StatusInternalServerError)
        return
    }
    
    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(profile)
}