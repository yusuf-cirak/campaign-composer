# 18: Teslim paketi

Status: ready-for-human

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): D24; CLAUDE.md (Teslim edilecekler)

## Ne yapılacak

Projeyi ilk kez gören biri README'yi izleyerek birkaç dakikada çalıştırır ve ne yapıldığını anlar.

## Önce bitmesi gerekenler

- [15: Hazır dashboard ve izler](15-gozlemlenebilirlik.md)
- [16: Eval seti](16-eval.md)
- [17: Arayüzü son haline getirme](17-arayuz-son-kontrol.md)

## Dikkat

- `ai-sessions/` formatı bilinmiyor; önce kullanıcıdan case'in ilgili bölümü istenir.

## Kabul kriterleri

- [x] Temiz bir kopyada `docker compose up`, `make test` ve `make test-e2e` README'deki haliyle çalışır
  - 50df4cf klonunda denendi. `docker compose up`: 36 saniyede hazır, yedi örnek de tarayıcıda çalıştı, bir kampanya gönderildi. `make test-e2e` geçti. `make test`: arayüz 161 test geçti, Go tarafı ilk koşuda bir testten kaldı, ikincide tamamen geçti (Comments)
- [x] README kurulum, kısa mimari, örnek istekler, servis adresleri ve bilinen sınırları içerir
  - `README.md`
- [x] `DECISIONS.md` ve `docs/adr/` son koda uyar
  - Bütün `D` maddeleri ve ADR 0001–0035 kodla karşılaştırıldı; geride kalan cümleler düzeltildi (`8580f85`)
- [ ] `ai-sessions/` istenen formattadır ve email, yerel yol ve anahtar içermez
- [x] Git geçmişinde anahtar bulunmaz
  - Bütün dalların geçmişi anahtar, `.env` ve özel anahtar dosyası için tarandı; bulunmadı

## Comments

- **Kalan iş:** `ai-sessions/` için case'in istediği format kullanıcıdan alınmalı. Export commit'ten önce email, yerel yol ve anahtar için taranır.
- **Arada kalan test:** `TestSend_FiveThousandPeopleAndFiveWorkers` iki kez kaldı. Neden çift mesaj değildir: iki istek provider'a bir öncekinden sonraki saniye dolmadan vardı, 429 aldı ve reddedilen 200 kişiye yeniden gönderildi (D20'nin bilinen sınırı). Test hiç 429 olmamasını bekliyordu. Artık herkesin tam bir kez kabul edildiğini ve isteklerin en fazla %10'unun reddedildiğini sınar; limit bozulunca kaldığı denendi.
