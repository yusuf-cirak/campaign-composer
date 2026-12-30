# 07: Gerçek LLM ile çalışma ve maliyet koruması

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5 (Maliyet ve retry); D11, D23, D29, D35

## Ne yapılacak

`AI_API_KEY` tanımlanınca serbest istekler gerçek LLM ile yanıtlanır. Harcama günlük tavanı aşamaz ve gereksiz çağrı yapılmaz.

## Önce bitmesi gerekenler

- [01: Bifrost denemesi](01-bifrost-denemesi.md)
- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Testler API key istemez; Bifrost yerel sahte sunucuya yönlendirilir.

## Kabul kriterleri

- [x] Case'teki İstanbul isteği gerçek LLM ile uçtan uca taslak üretir
  - 30 Aralık 2026, yerel `gemma4:12b`: kural, SMS ve email tarayıcıda canlı yazıldı, taslak başlatmaya hazır oldu. Canlı modu kullanıcı da denedi
- [x] 429 ve 5xx'te en fazla bir tekrar yapılır, `Retry-After` uygulanır
  - `TestWrite_RepeatsOnlyARefusalToStart`, `TestLiveMode_FreeTextBecomesADraftAndItsPriceIsKept` (429, 2 sn), `TestLiveMode_FailuresAreRepeatedAtMostOnce`
- [x] Timeout veya akış başladıktan sonraki hatada tekrar yapılmaz
  - `TestWrite_RepeatsOnlyARefusalToStart`, `TestLive_TimeoutIsOneRequestAndCountsAsPaid`, `TestLiveMode_FailuresAreRepeatedAtMostOnce`
- [x] 20 eşzamanlı istek günlük tavanı aşamaz; tavan dolunca ekranda nedeni yazılır
  - `TestBudget_ParallelCampaignsStopAtTheLimit`; ekrandaki metin: `messages.ts`, `budget_exhausted`
- [x] Yarıda kalan çağrının ayırdığı bütçe sonsuza dek kilitli kalmaz
  - `TestBudget_ReservationsOfDeadCallsEndWithTheDay`: ayrılan para o günün harcaması sayılır, ertesi gün sıfırdan başlar
- [x] Fiyatı bilinmeyen modelle uygulama açılmaz
  - `TestNewLive_RefusesAnUnknownPrice`; worker elle de denendi: `the price of ai model "claude-yeni" is unknown`, çıkış kodu 1
- [x] Limit dolunca `GET` ve elle düzenleme çalışmaya devam eder; 429 `Retry-After` taşır
  - `TestLimits_CountOnlyRequestsThatMayStartTheAI`
- [x] Kimlik ve IP limitleri çalışır; uydurma `X-Forwarded-For` limiti aşamaz
  - `TestLimits_CountOnlyRequestsThatMayStartTheAI`; nginx üzerinden: `TestWeb_InventedAddressDoesNotPassTheLimit`
- [x] Her çağrının token'ı ve maliyeti kaydedilir; istek metni loglarda bulunmaz
  - `TestLiveMode_FreeTextBecomesADraftAndItsPriceIsKept`

## Comments

- **Yerel modelin kural hatası:** Case'teki istek ayakkabıdan söz etmez, ama `gemma4:12b` 4 denemenin 3'ünde kurala "kategori ayakkabı" ekledi. Benzer eval cümlesinde 3 denemenin hiçbirinde eklemedi. Claude ile denenmedi. Ekran kuralı düz cümleyle gösterdiği için pazarlamacı hatayı başlatmadan önce görebilir.
- Kesilen veya zaman aşımına uğrayan çağrının gerçek fiyatı bilinmez; en yüksek fiyatı harcanmış sayılır.
- İstek limitleri tek `api` sürecinin belleğinde tutulur. İkinci bir `api` süreci açılırsa ortak bir yere taşınmalıdır.
