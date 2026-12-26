# 07: Gerçek LLM ile çalışma ve maliyet koruması

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5 (Maliyet ve retry); D11, D23, D29, D35

## Ne yapılacak

`AI_API_KEY` tanımlanınca serbest istekler gerçek LLM ile yanıtlanır. Harcama günlük tavanı aşamaz ve gereksiz çağrı yapılmaz.

## Önce bitmesi gerekenler

- [01: Bifrost denemesi](01-bifrost-denemesi.md)
- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Testler API key istemez; Bifrost yerel sahte sunucuya yönlendirilir.

## Kabul kriterleri

- [ ] Case'teki İstanbul isteği gerçek LLM ile uçtan uca taslak üretir
- [ ] 429 ve 5xx'te en fazla bir tekrar yapılır, `Retry-After` uygulanır
- [ ] Timeout veya akış başladıktan sonraki hatada tekrar yapılmaz
- [ ] 20 eşzamanlı istek günlük tavanı aşamaz; tavan dolunca ekranda nedeni yazılır
- [ ] Yarıda kalan çağrının ayırdığı bütçe sonsuza dek kilitli kalmaz
- [ ] Fiyatı bilinmeyen modelle uygulama açılmaz
- [ ] Limit dolunca `GET` ve elle düzenleme çalışmaya devam eder; 429 `Retry-After` taşır
- [ ] Kimlik ve IP limitleri çalışır; uydurma `X-Forwarded-For` limiti aşamaz
- [ ] Her çağrının token'ı ve maliyeti kaydedilir; istek metni loglarda bulunmaz
