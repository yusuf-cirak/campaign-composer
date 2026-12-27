# 01: Bifrost denemesi

Status: ready-for-human

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5; D29, D35

## Ne yapılacak

Bifrost'un planladığımız gibi çalıştığını kanıtlayan, sonra atılacak küçük bir program. Karar D35 buna dayanır; başarısız olursa LiteLLM'e geçilir. Sonuç bu dosyaya yazılır.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir.

## Dikkat

- Gerçek `AI_API_KEY` ister ve birkaç sent harcar. Key'i kullanıcı `.env` dosyasına yazar.
- Retry denemesi gerçek Claude'a değil, istekleri sayan yerel sahte sunucuya yapılır.

## Kabul kriterleri

- [ ] Opus 5.6'dan JSON şemasına uyan yanıt stream ile alınır
- [ ] İki seviyeli segment kuralı şeması kabul edilir
- [ ] Yanıtta girdi ve çıktı token sayısı bulunur
- [ ] Retry kapalıyken 500, 429 ve timeout durumlarının her birinde tam bir istek gider
- [ ] Bitiş nedeni okunabilir: kesilme, ret ve `schema_enforcement_failed` ayırt edilir
- [ ] Kullanılan sürüm ve sonuç `## Comments` altına yazılır; sonuç olumsuzsa D35 güncellenir

## Comments

- Bifrost `core` v1.21.0 yerel sahte sunucuyla denendi (`backend/internal/infrastructure/llm/live_test.go`). 500, 429, 529 ve timeout'un her birinde tek istek gider, bitiş nedenleri ayırt edilir, token sayıları okunur.
- Kalan: gerçek Opus 5.6'nın yanıtı ve segment kuralı şemasını kabul etmesi. Bunlar `AI_API_KEY` ister; bu yüzden kriterler işaretlenmedi.
