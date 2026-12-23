package downloader

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidURL           = errors.New("invalid or unsupported url")
	ErrPlaylistNotSupported = errors.New("playlists are not supported")
	ErrLiveStream           = errors.New("live streams are not supported")
	ErrFileTooLarge         = errors.New("file exceeds size limit")
	ErrDownloadTimeout      = errors.New("download timed out")
	ErrUnavailable          = errors.New("media is unavailable or restricted")
)

func UserFriendlyError(err error, maxSizeMB int64) string {
	switch {
	case errors.Is(err, ErrInvalidURL):
		return "Недействительная ссылка или неподдерживаемый сайт."
	case errors.Is(err, ErrPlaylistNotSupported):
		return "Отправлен плейлист. Поддерживается скачивание только одиночных видео."
	case errors.Is(err, ErrLiveStream):
		return "Прямые эфиры (Live) не поддерживаются."
	case errors.Is(err, ErrFileTooLarge):
		return fmt.Sprintf("Файл превышает допустимый лимит (%d МБ).", maxSizeMB)
	case errors.Is(err, ErrDownloadTimeout):
		return "Превышено время ожидания загрузки. Попробуйте позже."
	case errors.Is(err, ErrUnavailable):
		return "Видео недоступно, удалено или требует авторизации."
	default:
		return "Не удалось скачать медиа. Проверьте ссылку и попробуйте снова."
	}
}