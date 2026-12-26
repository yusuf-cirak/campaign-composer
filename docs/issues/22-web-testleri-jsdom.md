# 22: Arayüz testleri tarayıcısız çalışır

Status: ready-for-agent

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

- [ ] `package.json`, `package-lock.json` ve `web/Dockerfile` içinde `playwright`, `@vitest/browser-playwright`, `vitest-browser-react` ve Chromium kalmaz
- [ ] `web/Dockerfile` içindeki `test` hedefi bütün testleri geçer ve yakalanmamış hata vermez
- [ ] Yeniden bağlanma, taslak, klavye, onay pencereleri, 409 ve kayıp yanıt testleri korunur
- [ ] Silinen her test ve nedeni `## Comments` altına yazılır; yalnızca yerleşim, kaydırma, yazı tipi, çizilen renk ve azaltılmış hareket testleri silinir
- [ ] Bilerek bozulan bir davranış (örneğin 502 sonrası yeniden bağlanma) testi düşürür
