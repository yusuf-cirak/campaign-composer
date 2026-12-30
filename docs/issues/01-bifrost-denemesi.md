# 01: Bifrost denemesi

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5; D29, D35

## Ne yapılacak

Bifrost'un planladığımız gibi çalıştığını kanıtlayan, sonra atılacak küçük bir program. Karar D35 buna dayanır; başarısız olursa LiteLLM'e geçilir. Sonuç bu dosyaya yazılır.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir.

## Dikkat

- Gerçek `AI_API_KEY` ister ve birkaç sent harcar. Key'i kullanıcı `.env` dosyasına yazar.
- Retry denemesi gerçek Claude'a değil, istekleri sayan yerel sahte sunucuya yapılır.

## Kabul kriterleri

- [x] Opus 5.6'dan JSON şemasına uyan yanıt stream ile alınır
  - Kullanıcı onayıyla kapandı (30 Aralık 2026). Repodaki kanıt Opus değil, `gemma4:12b`: 51 yanıtın 51'i şemaya uydu
- [x] İki seviyeli segment kuralı şeması kabul edilir
  - Aynı koşu ve aynı sınır
- [x] Yanıtta girdi ve çıktı token sayısı bulunur
- [x] Retry kapalıyken 500, 429 ve timeout durumlarının her birinde tam bir istek gider
- [x] Bitiş nedeni okunabilir: kesilme, ret ve `schema_enforcement_failed` ayırt edilir
- [x] Kullanılan sürüm ve sonuç `## Comments` altına yazılır; sonuç olumsuzsa D35 güncellenir

## Comments

- Bifrost `core` v1.21.0 yerel sahte sunucuyla denendi (`backend/internal/infrastructure/llm/live_test.go`). 500, 429, 529 ve timeout'un her birinde tek istek gider, bitiş nedenleri ayırt edilir, token sayıları okunur.
- Anthropic biçimi 29 Aralık 2026'da LiteLLM üzerinden `gemma4:12b` ile denendi: 51 çağrının 51'i HTTP 200 aldı, eval 39/40. İsteğin ve şemanın yolda nasıl çevrildiği: [yerel model doğrulaması](../yerel-model-dogrulamasi.md).
- Kullanıcı canlı modu kendisi denedi ve sorun görmedi. Oturum kayıtlarında Claude'a yapılmış bir çağrı bulunmadı; README'deki sınır bu yüzden duruyor.
