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
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// counted is a phrase about a number, written as %s, for one and for other numbers.
type counted struct{ one, other string }

// language holds every phrase that the recap shows. Headlines have a line
// break where the large text breaks. A phrase with two values numbers them,
// since languages order them differently.
type language struct {
	font       string // Glyph set: Chinese, Japanese and Korean draw some characters differently.
	thousands  string
	decimal    string
	zeroIsOne  bool // French uses the singular for zero.
	units      []unit
	weekdays   [7]string // Sunday first, as busiestWeekday needs them.
	date       func(time.Time) string
	reading    string // Progress: files done, all files.
	keys       string
	titleNotes string
	title      string // Headline: the year.

	year, rhythm, model, work, persistence, end string // Kickers.

	prompts        counted // Headline.
	conversations  counted
	folders        counted
	inFolders      string // Conversations, folders.
	activeDays     counted
	busiestDay     string // Date, prompts.
	promptCount    counted
	streak         counted // Headline.
	busiestWeekday string
	peakHour       string // Start hour, end hour.
	responses      counted
	then           string
	tokens         string // Headline.
	tokensFew      string // The same for a number without a unit, if that differs.
	cached         string // Percentage, tokens written.
	toolCalls      counted
	subagents      counted
	favoriteTool   string // Tool, calls.
	callCount      counted
	deleted        string
	deletedCalls   counted
	longest        counted // Headline.
	longestPrompts counted
	seeYou         string    // Headline: next year.
	titles         [5]string // What kind of user the year shows, in the order of the title constants.
	share          string    // Printed after the animation: how to get a picture of it.
}

// unit is a large round number and its name.
type unit struct {
	size   float64
	name   string
	digits int // Decimal places.
}

var languages = map[string]*language{
	"en": {
		font: "latin", thousands: ",", decimal: ".",
		units:    []unit{{1e12, " trillion", 1}, {1e9, " billion", 1}, {1e6, " million", 1}},
		weekdays: [7]string{"Sundays", "Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays"},
		date:     func(t time.Time) string { return t.Format("January 2") },
		reading:  "Reading your year: %[1]s of %[2]s sessions",
		keys:     "Esc quit  Space pause  Left/Right scene  M mute  L language",
		title:    "%d Year Recap", titleNotes: "Based on sessions saved on this device",
		year: "Your year", rhythm: "Your rhythm", model: "Your favorite model",
		work: "Your work", persistence: "Your persistence", end: "Thanks for building",
		prompts:       counted{"%s\nprompt", "%s\nprompts"},
		conversations: counted{"%s conversation", "%s conversations"}, folders: counted{"%s folder", "%s folders"},
		inFolders:  "%[1]s in %[2]s",
		activeDays: counted{"%s active day", "%s active days"},
		busiestDay: "Busiest day: %[1]s, %[2]s", promptCount: counted{"%s prompt", "%s prompts"},
		streak:         counted{"%s day\nin a row", "%s days\nin a row"},
		busiestWeekday: "Busiest on %s", peakHour: "Peak hour: %02[1]d:00 to %02[2]d:00",
		responses: counted{"%s response", "%s responses"}, then: "Then",
		tokens:    "%s\ntokens",
		cached:    "%[1]s%% read from cache, %[2]s written by models",
		toolCalls: counted{"%s tool call", "%s tool calls"}, subagents: counted{"%s subagent started", "%s subagents started"},
		favoriteTool: "Favorite tool: %[1]s, %[2]s", callCount: counted{"%s call", "%s calls"},
		deleted:      "Saved sessions only. Deleted ones held at least",
		deletedCalls: counted{"%s more tool call", "%s more tool calls"},
		longest:      counted{"Active on\n%s day", "Active on\n%s days"},
		longestPrompts: counted{
			"Your longest conversation, with %s prompt", "Your longest conversation, with %s prompts",
		},
		seeYou: "See you\nin %d",
		titles: [...]string{"Marathon runner", "Night owl", "Early bird", "Weekend builder", "Steady builder"},
		share:  "To share it, run again with -card FILE (one picture) or -gif FILE (an animation).",
	},
	"zh": {
		font: "zh_hans", thousands: ",", decimal: ".",
		units:    []unit{{1e12, "万亿", 1}, {1e8, "亿", 0}, {1e4, "万", 0}},
		weekdays: [7]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"},
		date:     monthDay("月", "日"),
		reading:  "正在读取你的一年：%[1]s / %[2]s 个会话文件",
		keys:     "Esc 退出  空格 暂停  左/右 切换画面  M 静音  L 语言",
		title:    "%d\n年度回顾", titleNotes: "根据保存在本设备上的会话统计",
		year: "你的一年", rhythm: "你的节奏", model: "你最常用的模型",
		work: "你的工作", persistence: "你的坚持", end: "感谢你的创造",
		prompts:       always("%s\n条提示"),
		conversations: always("%s 次对话"), folders: always("%s 个文件夹"),
		inFolders:  "%[2]s中的 %[1]s",
		activeDays: always("活跃 %s 天"),
		busiestDay: "最忙的一天：%[1]s，%[2]s", promptCount: always("%s 条提示"),
		streak:         always("连续\n%s 天"),
		busiestWeekday: "%s最忙", peakHour: "高峰时段：%02[1]d:00 至 %02[2]d:00",
		responses: always("%s 次回复"), then: "其次",
		tokens:    "%s\ntoken",
		cached:    "%[1]s%% 读取自缓存，模型写出 %[2]s",
		toolCalls: always("%s 次工具调用"), subagents: always("启动 %s 个子代理"),
		favoriteTool: "最常用的工具：%[1]s，%[2]s", callCount: always("%s 次"),
		deleted: "仅统计已保存的会话。已删除的会话中至少", deletedCalls: always("还有 %s 次工具调用"),
		longest: always("持续\n%s 天"), longestPrompts: always("你最长的一次对话，共 %s 条提示"),
		seeYou: "%d 年\n再见",
		titles: [...]string{"马拉松选手", "夜猫子", "早起的鸟儿", "周末建造者", "稳健的建造者"},
		share:  "想分享的话，请加上 -card FILE（一张图片）或 -gif FILE（动画）再运行一次。",
	},
	"ja": {
		font: "ja", thousands: ",", decimal: ".",
		units:    []unit{{1e12, "兆", 1}, {1e8, "億", 0}, {1e4, "万", 0}},
		weekdays: [7]string{"日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"},
		date:     monthDay("月", "日"),
		reading:  "1年分のセッションを読み込み中: %[1]s / %[2]s",
		keys:     "Esc 終了  Space 一時停止  左/右 場面  M 消音  L 言語",
		title:    "%d年の\n振り返り", titleNotes: "この端末に保存されたセッションから集計",
		year: "あなたの1年", rhythm: "あなたのリズム", model: "いちばん使ったモデル",
		work: "あなたの仕事", persistence: "あなたの粘り強さ", end: "今年もありがとうございました",
		prompts:       always("%s\nプロンプト"),
		conversations: always("%s件の会話"), folders: always("%s個のフォルダ"),
		inFolders:  "%[2]sで%[1]s",
		activeDays: always("活動した日: %s日"),
		busiestDay: "いちばん忙しかった日: %[1]s、%[2]s", promptCount: always("%sプロンプト"),
		streak:         always("%s日\n連続"),
		busiestWeekday: "%sがいちばん活発", peakHour: "ピークの時間帯: %02[1]d:00から%02[2]d:00",
		responses: always("%s回の応答"), then: "続いて",
		tokens:    "%s\nトークン",
		cached:    "%[1]s%%はキャッシュの読み取り、モデルが書いたのは%[2]s",
		toolCalls: always("ツール呼び出し %s回"), subagents: always("サブエージェントの起動 %s回"),
		favoriteTool: "いちばん使ったツール: %[1]s、%[2]s", callCount: always("%s回"),
		deleted: "保存済みのセッションのみ。削除済みの分に、少なくとも", deletedCalls: always("あと%s回のツール呼び出しがありました"),
		longest: always("%s日間\n続いた会話"), longestPrompts: always("いちばん長い会話で、%sプロンプト"),
		seeYou: "%d年も\nよろしく",
		titles: [...]string{"マラソンランナー", "夜型", "朝型", "週末ビルダー", "コツコツ型"},
		share:  "共有するには、-card FILE（1枚の画像）か -gif FILE（アニメーション）を付けてもう一度実行してください。",
	},
	"ko": {
		font: "ko", thousands: ",", decimal: ".",
		units:    []unit{{1e12, "조", 1}, {1e8, "억", 0}, {1e4, "만", 0}},
		weekdays: [7]string{"일요일", "월요일", "화요일", "수요일", "목요일", "금요일", "토요일"},
		date:     monthDay("월 ", "일"),
		reading:  "1년치 세션을 읽는 중: %[1]s / %[2]s",
		keys:     "Esc 종료  Space 일시정지  좌/우 장면  M 음소거  L 언어",
		title:    "%d년\n연말 결산", titleNotes: "이 기기에 저장된 세션을 기준으로 집계",
		year: "당신의 한 해", rhythm: "당신의 리듬", model: "가장 많이 쓴 모델",
		work: "당신의 작업", persistence: "당신의 끈기", end: "함께해 주셔서 감사합니다",
		prompts:       always("%s개\n프롬프트"),
		conversations: always("대화 %s개"), folders: always("폴더 %s개"),
		inFolders:  "%[2]s에서 %[1]s",
		activeDays: always("활동한 날 %s일"),
		busiestDay: "가장 바빴던 날: %[1]s, %[2]s", promptCount: always("프롬프트 %s개"),
		streak:         always("%s일\n연속"),
		busiestWeekday: "%s에 가장 활발", peakHour: "가장 바쁜 시간: %02[1]d:00~%02[2]d:00",
		responses: always("응답 %s회"), then: "그다음",
		tokens:    "%s\n토큰",
		cached:    "%[1]s%%는 캐시에서 읽음, 모델이 쓴 양은 %[2]s",
		toolCalls: always("도구 호출 %s회"), subagents: always("서브에이전트 실행 %s회"),
		favoriteTool: "가장 많이 쓴 도구: %[1]s, %[2]s", callCount: always("%s회"),
		deleted: "저장된 세션만 집계. 삭제된 세션에 최소", deletedCalls: always("%s회의 도구 호출이 더 있었습니다"),
		longest: always("%s일간\n이어진 대화"), longestPrompts: always("가장 긴 대화, 프롬프트 %s개"),
		seeYou: "%d년에\n만나요",
		titles: [...]string{"마라토너", "올빼미형", "아침형", "주말 빌더", "꾸준형"},
		share:  "공유하려면 -card FILE(이미지 한 장) 또는 -gif FILE(애니메이션)을 붙여 다시 실행하세요.",
	},
	"de": {
		font: "latin", thousands: ".", decimal: ",",
		units:    []unit{{1e12, " Billionen", 1}, {1e9, " Milliarden", 1}, {1e6, " Millionen", 1}},
		weekdays: [7]string{"sonntags", "montags", "dienstags", "mittwochs", "donnerstags", "freitags", "samstags"},
		date: dayMonth("%d. %s", "Januar", "Februar", "März", "April", "Mai", "Juni",
			"Juli", "August", "September", "Oktober", "November", "Dezember"),
		reading: "Dein Jahr wird gelesen: %[1]s von %[2]s Sitzungen",
		keys:    "Esc Ende  Leertaste Pause  Links/Rechts Szene  M Ton aus  L Sprache",
		title:   "Jahresrückblick\n%d", titleNotes: "Aus den auf diesem Gerät gespeicherten Sitzungen",
		year: "Dein Jahr", rhythm: "Dein Rhythmus", model: "Dein Lieblingsmodell",
		work: "Deine Arbeit", persistence: "Deine Ausdauer", end: "Danke fürs Bauen",
		prompts:       counted{"%s\nPrompt", "%s\nPrompts"},
		conversations: counted{"%s Unterhaltung", "%s Unterhaltungen"}, folders: counted{"%s Ordner", "%s Ordnern"},
		inFolders:  "%[1]s in %[2]s",
		activeDays: counted{"%s aktiver Tag", "%s aktive Tage"},
		busiestDay: "Aktivster Tag: %[1]s, %[2]s", promptCount: counted{"%s Prompt", "%s Prompts"},
		streak:         counted{"%s Tag\nin Folge", "%s Tage\nin Folge"},
		busiestWeekday: "Am aktivsten %s", peakHour: "Aktivste Stunde: %02[1]d:00 bis %02[2]d:00",
		responses: counted{"%s Antwort", "%s Antworten"}, then: "Danach",
		tokens:    "%s\nTokens",
		cached:    "%[1]s %% aus dem Cache gelesen, %[2]s von Modellen geschrieben",
		toolCalls: counted{"%s Werkzeugaufruf", "%s Werkzeugaufrufe"}, subagents: counted{"%s Subagent gestartet", "%s Subagenten gestartet"},
		favoriteTool: "Lieblingswerkzeug: %[1]s, %[2]s", callCount: counted{"%s Aufruf", "%s Aufrufe"},
		deleted:      "Nur gespeicherte Sitzungen. Gelöschte enthielten mindestens",
		deletedCalls: counted{"%s weiteren Werkzeugaufruf", "%s weitere Werkzeugaufrufe"},
		longest:      counted{"An %s Tag\naktiv", "An %s Tagen\naktiv"},
		longestPrompts: counted{
			"Deine längste Unterhaltung, mit %s Prompt", "Deine längste Unterhaltung, mit %s Prompts",
		},
		seeYou: "Bis\n%d",
		titles: [...]string{"Marathonläufer", "Nachteule", "Frühaufsteher", "Wochenendbastler", "Stetiger Baumeister"},
		share:  "Zum Teilen noch einmal mit -card FILE (ein Bild) oder -gif FILE (eine Animation) starten.",
	},
	"fr": {
		font: "latin", thousands: " ", decimal: ",", zeroIsOne: true,
		units:    []unit{{1e12, " billions", 1}, {1e9, " milliards", 1}, {1e6, " millions", 1}},
		weekdays: [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
		date: func(t time.Time) string {
			s := dayMonth("%d %s", "janvier", "février", "mars", "avril", "mai", "juin",
				"juillet", "août", "septembre", "octobre", "novembre", "décembre")(t)
			if t.Day() == 1 {
				return "1er" + s[1:]
			}
			return s
		},
		reading: "Lecture de votre année : %[1]s sessions sur %[2]s",
		keys:    "Échap quitter  Espace pause  Gauche/Droite scène  M muet  L langue",
		title:   "Rétrospective\n%d", titleNotes: "D'après les sessions enregistrées sur cet appareil",
		year: "Votre année", rhythm: "Votre rythme", model: "Votre modèle préféré",
		work: "Votre travail", persistence: "Votre persévérance", end: "Merci d'avoir créé avec nous",
		prompts:       counted{"%s\nprompt", "%s\nprompts"},
		conversations: counted{"%s conversation", "%s conversations"}, folders: counted{"%s dossier", "%s dossiers"},
		inFolders:  "%[1]s dans %[2]s",
		activeDays: counted{"%s jour actif", "%s jours actifs"},
		busiestDay: "Jour le plus actif : %[1]s, %[2]s", promptCount: counted{"%s prompt", "%s prompts"},
		streak:         counted{"%s jour\nd'affilée", "%s jours\nd'affilée"},
		busiestWeekday: "Activité maximale le %s", peakHour: "Heure de pointe : de %02[1]d:00 à %02[2]d:00",
		responses: counted{"%s réponse", "%s réponses"}, then: "Ensuite",
		tokens: "%s\nde tokens", tokensFew: "%s\ntokens",
		cached:    "%[1]s %% lus depuis le cache, %[2]s écrits par les modèles",
		toolCalls: counted{"%s appel d'outil", "%s appels d'outils"}, subagents: counted{"%s sous-agent lancé", "%s sous-agents lancés"},
		favoriteTool: "Outil préféré : %[1]s, %[2]s", callCount: counted{"%s appel", "%s appels"},
		deleted:      "Sessions enregistrées seulement. Les supprimées comptaient au moins",
		deletedCalls: counted{"%s autre appel d'outil", "%s autres appels d'outils"},
		longest:      counted{"%s jour\nd'activité", "%s jours\nd'activité"},
		longestPrompts: counted{
			"Votre plus longue conversation, avec %s prompt", "Votre plus longue conversation, avec %s prompts",
		},
		seeYou: "Rendez-vous\nen %d",
		titles: [...]string{"Marathonien", "Oiseau de nuit", "Lève-tôt", "Bâtisseur du week-end", "Bâtisseur régulier"},
		share:  "Pour le partager, relancez avec -card FILE (une image) ou -gif FILE (une animation).",
	},
	"es": {
		font: "latin", thousands: ".", decimal: ",",
		units:    []unit{{1e12, " billones", 1}, {1e9, " mil millones", 1}, {1e6, " millones", 1}},
		weekdays: [7]string{"domingos", "lunes", "martes", "miércoles", "jueves", "viernes", "sábados"},
		date: dayMonth("%d de %s", "enero", "febrero", "marzo", "abril", "mayo", "junio",
			"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"),
		reading: "Leyendo tu año: %[1]s de %[2]s sesiones",
		keys:    "Esc salir  Espacio pausa  Izq./Der. escena  M silencio  L idioma",
		title:   "Resumen anual\n%d", titleNotes: "Según las sesiones guardadas en este dispositivo",
		year: "Tu año", rhythm: "Tu ritmo", model: "Tu modelo favorito",
		work: "Tu trabajo", persistence: "Tu constancia", end: "Gracias por crear",
		prompts:       counted{"%s\nprompt", "%s\nprompts"},
		conversations: counted{"%s conversación", "%s conversaciones"}, folders: counted{"%s carpeta", "%s carpetas"},
		inFolders:  "%[1]s en %[2]s",
		activeDays: counted{"%s día activo", "%s días activos"},
		busiestDay: "Día más activo: %[1]s, %[2]s", promptCount: counted{"%s prompt", "%s prompts"},
		streak:         counted{"%s día\nseguido", "%s días\nseguidos"},
		busiestWeekday: "Más actividad los %s", peakHour: "Hora punta: de %02[1]d:00 a %02[2]d:00",
		responses: counted{"%s respuesta", "%s respuestas"}, then: "Después",
		tokens: "%s\nde tokens", tokensFew: "%s\ntokens",
		cached:    "%[1]s %% leídos de la caché, %[2]s escritos por los modelos",
		toolCalls: counted{"%s llamada a herramientas", "%s llamadas a herramientas"}, subagents: counted{"%s subagente iniciado", "%s subagentes iniciados"},
		favoriteTool: "Herramienta favorita: %[1]s, %[2]s", callCount: counted{"%s llamada", "%s llamadas"},
		deleted:      "Solo sesiones guardadas. Las eliminadas tenían al menos",
		deletedCalls: counted{"%s llamada a herramientas más", "%s llamadas a herramientas más"},
		longest:      counted{"%s día\nde actividad", "%s días\nde actividad"},
		longestPrompts: counted{
			"Tu conversación más larga, con %s prompt", "Tu conversación más larga, con %s prompts",
		},
		seeYou: "Nos vemos\nen %d",
		titles: [...]string{"Maratonista", "Búho nocturno", "Madrugador", "Constructor de fin de semana", "Constructor constante"},
		share:  "Para compartirlo, ejecútalo de nuevo con -card FILE (una imagen) o -gif FILE (una animación).",
	},
}

// languageOrder is the order in which the L key goes through the languages.
var languageOrder = []string{"en", "zh", "ja", "ko", "de", "fr", "es"}

// always is a phrase of a language without a plural.
func always(s string) counted { return counted{s, s} }

func monthDay(month, day string) func(time.Time) string {
	return func(t time.Time) string { return fmt.Sprintf("%d%s%d%s", t.Month(), month, t.Day(), day) }
}

func dayMonth(format string, months ...string) func(time.Time) string {
	return func(t time.Time) string { return fmt.Sprintf(format, t.Day(), months[t.Month()-1]) }
}

// findLanguage returns the code of the language that a tag names, such as ja,
// zh-CN or de_DE.UTF-8.
func findLanguage(tag string) (string, bool) {
	code := strings.ToLower(tag)
	if i := strings.IndexAny(code, "-_.@"); i >= 0 {
		code = code[:i]
	}
	_, ok := languages[code]
	return code, ok
}

// systemLanguage returns the language of the locale variables, else English.
func systemLanguage(env func(string) string) string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := env(name); v != "" {
			if code, ok := findLanguage(v); ok {
				return code
			}
			break
		}
	}
	return "en"
}

func languageCodes() string { return strings.Join(slices.Sorted(maps.Keys(languages)), ", ") }

// number formats n with thousands separators.
func (l *language) number(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + l.thousands + s[i:]
	}
	return s
}

// scaled formats a large number in words: 61.6 billion.
func (l *language) scaled(n int64) string {
	for _, u := range l.units {
		v := float64(n) / u.size
		if v < 1 {
			continue
		}
		if u.digits == 0 {
			return l.number(int64(v+0.5)) + u.name
		}
		return strings.Replace(fmt.Sprintf("%.*f", u.digits, v), ".", l.decimal, 1) + u.name
	}
	return l.number(n)
}

// count fills in a phrase about n.
func (l *language) count(c counted, n int64) string {
	f := c.other
	if n == 1 || n == 0 && l.zeroIsOne {
		f = c.one
	}
	return fmt.Sprintf(f, l.number(n))
}
