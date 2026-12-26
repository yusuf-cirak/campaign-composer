# 22: Arayüz testleri tarayıcısız çalışır

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §12; D53, D62; [ADR 0026](../adr/0026-arayuz-kutuphaneleri.md)

## Ne yapılacak

`web/` testleri Playwright'ın Chromium'u yerine jsdom ve Testing Library ile çalışır. Davranış testleri korunur.

## Önce bitmesi gerekenler

Yok, hemen başlanabilir. Backend gerekmez.

## Dikkat

- jsdom'da `EventSource` yoktur, testte `eventsource` paketi kullanılır. `fetch` ve `EventSource` göreli adres kabul etmez.
- Yerleşim ölçen test jsdom'da her zaman geçer, çünkü bütün ölçüler 0'dır. Taşınmaz, silinir.
- Denemede MSW, kapanan bağlantıda iki yakalanmamış hata verdi (ADR 0026).

## Kabul kriterleri

- [x] `package.json`, `package-lock.json` ve `web/Dockerfile` içinde `playwright`, `@vitest/browser-playwright`, `vitest-browser-react` ve Chromium kalmaz (`package-lock.json` içinde kalan ad için Comments'e bak)
- [x] `web/Dockerfile` içindeki `test` hedefi bütün testleri geçer ve yakalanmamış hata vermez (27 Aralık 2026: 8 dosya, 121 test, 27 saniye)
- [x] Yeniden bağlanma, taslak, klavye, onay pencereleri, 409 ve kayıp yanıt testleri korunur
  - Yeniden bağlanma: `use-campaign-live.test.tsx`, on testin tamamı
  - Taslak: `use-typed-draft.test.tsx`; `text written before the page opened appears at once`; `an interrupted text is removed and announced`
  - Klavye: `from request to launch and stop with the keyboard alone`
  - Onay pencereleri: `double clicking to the review never launches; the dialog starts on cancel`; `a change while the dialog is open closes it`; `stop, continue and finish ask first and start on cancel`
  - 409: `stale version: …` (iki test); `launching an outdated campaign asks again`; `409: the screen shows what another tab did and nothing is repeated`
  - Kayıp yanıt: `trying again after a lost answer sends the same key`; `a lost answer while saving keeps the text`; `a lost launch answer shows what really happened, without a second launch`; `a launch that never arrived is reported and not repeated`; `a lost answer is reported and not repeated`
- [x] Silinen her test ve nedeni `## Comments` altına yazılır; yalnızca yerleşim, kaydırma, yazı tipi, çizilen renk ve azaltılmış hareket testleri silinir
- [x] Bilerek bozulan bir davranış (örneğin 502 sonrası yeniden bağlanma) testi düşürür: `connection.ts` içindeki kapanınca yeniden bağlanma satırı kaldırıldı, `reconnects by itself after a 502, where the browser gives up` ve `reads the API after three failures and returns to the stream` düştü. Satır geri kondu.

## Comments

**Silinen testler** (207 testten 100'ü):

| Dosya | Test | Adet | Neden |
|---|---|---|---|
| `app.test.tsx` | `Geologica from the bundle covers Turkish letters and the lira sign` | 1 | Yazı tipi |
| `flow.test.tsx` | `reduced motion: nothing moves and nothing is missing` | 1 | Azaltılmış hareket |
| `flow.test.tsx` | `the worst realistic data fits every step at …` | 5 | Yerleşim |
| `flow.test.tsx` | `the worst realistic data fits the review and the tracking at …` | 5 | Yerleşim |
| `preparation.test.tsx` | `the last written letter stays on screen at …` | 4 | Kaydırma |
| `preparation.test.tsx` | `following stops once the reader scrolls` | 1 | Kaydırma |
| `steps.test.tsx` | `%s, step %i fits …` | 30 | Yerleşim |
| `steps.test.tsx` | `an open instruction box and the email editor still fit 1280 x 690` | 1 | Yerleşim |
| `tracking.test.tsx` | `%s has no sideways overflow at …` | 52 | Yerleşim |

**Yerine eklenenler** (14): Her takip senaryosu açılır (`%s opens`, 13 test). En kötü veride bilinmeyen kodlar ve uzun adres ekranda kalır (`codes and lengths the screen did not expect are shown, not dropped`).

**Bir bölümü çıkarılan testler:** Klavye testinde odak çizgisinin rengi, geçmiş ve tek kanal testlerinde 360 px genişlik, uyarı testinde "ekranda görünüyor" ölçümü, durum şekilleri testinde dolgu rengi. Telefondaki kanal satırı testi artık kaydırmayı değil, satırın kanalın kartına odak götürdüğünü sınar.

**`package-lock.json`:** `@vitest/browser-playwright` adı, `vitest` paketinin kendi isteğe bağlı `peerDependencies` listesinde geçer. Paket kurulmaz.

**MSW'nin iki yakalanmamış hatası:** `setupServer` yanıtı sahte bir soketten verir; akış istemci tarafından kapatılınca Node'un `fetch`'i hata atar. Testler MSW'nin `fetch`'i doğrudan karşılayan parçasını kullanır (`web/src/test/server.ts`), hata oluşmaz.

**Bulunan hata:** Takipte onaylanan işlemden sonra pencere animasyonsuz kapanırsa odak sayfadan düşüyordu. Artık kanalın kartında kalır (`use-channel-control.tsx`).

**nginx:** `web/Dockerfile` son aşaması arayüzü nginx ile sunar (`web/nginx.conf`). Derleme klasörü artık repo köküdür: `docker build -f web/Dockerfile .`
