package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Структуры для ответа от OpenWeatherMap
type WeatherResponse struct {
	Main struct {
		Temp     float64 `json:"temp"`
		Pressure int     `json:"pressure"`
		Humidity int     `json:"humidity"`
	} `json:"main"`
	Weather []struct {
		Description string `json:"description"`
		Icon        string `json:"icon"`
	} `json:"weather"`
	Wind struct {
		Speed float64 `json:"speed"`
	} `json:"wind"`
	Name string `json:"name"`
}

type ForecastResponse struct {
	List []struct {
		Dt   int64 `json:"dt"`
		Main struct {
			Temp float64 `json:"temp"`
		} `json:"main"`
		Weather []struct {
			Description string `json:"description"`
		} `json:"weather"`
	} `json:"list"`
	City struct {
		Name string `json:"name"`
	} `json:"city"`
}

func main() {
	// Получение токенов из переменных окружения
	botToken := os.Getenv("TELEGRAM_BOT_TOKEN")
	weatherAPIKey := os.Getenv("OPENWEATHER_API_KEY")

	if botToken == "" || weatherAPIKey == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN и OPENWEATHER_API_KEY должны быть установлены")
	}

	// Создание бота
	bot, err := tgbotapi.NewBotAPI(botToken)
	if err != nil {
		log.Panic(err)
	}

	bot.Debug = true
	log.Printf("Авторизован как %s", bot.Self.UserName)

	// Конфигурация обновлений
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	// Обработка сообщений
	for update := range updates {
		if update.Message == nil {
			continue
		}

		text := update.Message.Text
		chatID := update.Message.Chat.ID

		var response string

		switch {
		case text == "/start":
			response = "🌤️ Привет! Я бот для прогноза погоды.\n\n" +
				"Доступные команды:\n" +
				"/weather [город] - погода сейчас\n" +
				"/forecast [город] - прогноз на 5 дней\n" +
				"/help - помощь"

		case strings.HasPrefix(text, "/weather"):
			city := strings.TrimSpace(strings.TrimPrefix(text, "/weather"))
			if city == "" {
				response = "❌ Пожалуйста, укажите город после /weather\n" +
					"Например: /weather Москва"
			} else {
				weather, err := getCurrentWeather(city, weatherAPIKey)
				if err != nil {
					response = "❌ Не удалось получить погоду. Проверьте название города."
				} else {
					response = formatCurrentWeather(weather)
				}
			}

		case strings.HasPrefix(text, "/forecast"):
			city := strings.TrimSpace(strings.TrimPrefix(text, "/forecast"))
			if city == "" {
				response = "❌ Пожалуйста, укажите город после /forecast\n" +
					"Например: /forecast Москва"
			} else {
				forecast, err := getWeatherForecast(city, weatherAPIKey)
				if err != nil {
					response = "❌ Не удалось получить прогноз. Проверьте название города."
				} else {
					response = formatForecast(forecast)
				}
			}

		case text == "/help":
			response = "📋 Доступные команды:\n" +
				"/weather [город] - погода сейчас\n" +
				"/forecast [город] - прогноз на 5 дней\n" +
				"/help - помощь\n\n" +
				"Примеры:\n" +
				"/weather Москва\n" +
				"/forecast Санкт-Петербург"

		default:
			response = "🤔 Неизвестная команда. Используйте /help для списка команд"
		}

		// Отправка ответа
		msg := tgbotapi.NewMessage(chatID, response)
		bot.Send(msg)
	}
}

// Получение текущей погоды
func getCurrentWeather(city, apiKey string) (*WeatherResponse, error) {
	url := fmt.Sprintf("https://api.openweathermap.org/data/2.5/weather?q=%s&appid=%s&units=metric&lang=ru", city, apiKey)

	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ошибка API: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var weather WeatherResponse
	err = json.Unmarshal(body, &weather)
	if err != nil {
		return nil, err
	}

	return &weather, nil
}

// Получение прогноза погоды
func getWeatherForecast(city, apiKey string) (*ForecastResponse, error) {
	url := fmt.Sprintf("https://api.openweathermap.org/data/2.5/forecast?q=%s&appid=%s&units=metric&lang=ru", city, apiKey)

	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ошибка API: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var forecast ForecastResponse
	err = json.Unmarshal(body, &forecast)
	if err != nil {
		return nil, err
	}

	return &forecast, nil
}

// Форматирование текущей погоды
func formatCurrentWeather(w *WeatherResponse) string {
	temp := w.Main.Temp
	description := w.Weather[0].Description
	humidity := w.Main.Humidity
	pressure := w.Main.Pressure
	windSpeed := w.Wind.Speed
	city := w.Name

	emoji := getWeatherEmoji(description)

	return fmt.Sprintf(
		"%s Погода в %s:\n\n"+
			"🌡️ Температура: %.1f°C\n"+
			"📝 Описание: %s\n"+
			"💧 Влажность: %d%%\n"+
			"📊 Давление: %d hPa\n"+
			"💨 Ветер: %.1f м/с",
		emoji, city, temp, description, humidity, pressure, windSpeed,
	)
}

// Форматирование прогноза
func formatForecast(f *ForecastResponse) string {
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("📅 Прогноз погоды в %s на 5 дней:\n\n", f.City.Name))

	// Берем по одному прогнозу в день (каждые 24 часа)
	dayCount := 0
	lastDate := ""

	for _, item := range f.List {
		forecastTime := time.Unix(item.Dt, 0)
		dateStr := forecastTime.Format("02.01")

		// Берем прогноз на 12:00 каждого дня
		if forecastTime.Hour() == 12 && dateStr != lastDate && dayCount < 5 {
			temp := item.Main.Temp
			description := item.Weather[0].Description
			emoji := getWeatherEmoji(description)

			builder.WriteString(fmt.Sprintf(
				"%s %s: %.1f°C, %s\n",
				emoji, dateStr, temp, description,
			))

			lastDate = dateStr
			dayCount++
		}
	}

	return builder.String()
}

// Получение эмодзи для погоды
func getWeatherEmoji(description string) string {
	desc := strings.ToLower(description)

	switch {
	case strings.Contains(desc, "ясно"):
		return "☀️"
	case strings.Contains(desc, "облачно"):
		return "☁️"
	case strings.Contains(desc, "дождь"):
		return "🌧️"
	case strings.Contains(desc, "снег"):
		return "❄️"
	case strings.Contains(desc, "туман"):
		return "🌫️"
	case strings.Contains(desc, "гроза"):
		return "⛈️"
	default:
		return "🌤️"
	}
}
