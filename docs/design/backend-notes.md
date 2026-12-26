# Frontend'in backend'den beklediği değişiklikler

Arayüz sahte API'yle bitirilirken ortaya çıkan ve backend yazılırken uygulanması gereken işler. API'nin tek kaynağı [spec.md](../spec.md)'dir; alan ve kodlar oradadır. Burada yalnızca **ne yapılacağı, yapılmazsa ekranda ne bozulacağı ve hangi ticket'ta yapılacağı** yazar. İş bitince satır işaretlenir.

## Sözleşmeye eklenenler

Spec §8'e yazıldı, backend bu adları üretmelidir.

- [ ] **`issues[].code`**: `too_long`, `empty`, `unknown_variable`, `link_not_allowed`, `discount_changed`. Ticket [05](../issues/05-icerik-uretimi.md).
- [ ] **`blocked[].reason`**: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`. Ticket [21](../issues/21-kapali-adresler.md).
- [ ] **`delivery.reasons[].reason`**: Atlanan, başarısız ve doğrulanamayanların kodları. Bilinmeyen kod ekranda "Diğer nedenler" olur, sayı kaybolmaz. Ticket [11](../issues/11-izin-degisimi.md), [12](../issues/12-provider-hatalari.md), [19](../issues/19-teslim-sonucu.md), [20](../issues/20-iptal.md).
- [ ] **`unrecognized_error` ve `unresolved_variable`**: Yeni başarısızlık nedenleri. Ekran bilmediği için "Diğer nedenler" altında gösterir; Türkçe metin istenirse `web/src/lib/delivery.ts` dosyasına eklenir. Ticket [10](../issues/10-gonderim.md), [19](../issues/19-teslim-sonucu.md).
- [ ] **`draft.replay`**: Bağlantı açılırken gönderilen eski parçalarda `true`. Yoksa yenilenen sayfa metni baştan harf harf yazar. Ticket [05](../issues/05-icerik-uretimi.md).
- [ ] **`cancel`**: Gövdesi `{}`. Yanıtta `delivery.status` `sending`, `cancelling`, `cancelled` veya `completed`, neden `delivery.cancel_reason` alanındadır. Ticket [20](../issues/20-iptal.md).

## Davranışlar

- [ ] **`server_time`, verinin veritabanından okunduğu andır (DB saati), yanıtın gönderildiği an değil.** Ekran, elindekinden eski `server_time` taşıyan durumu atar. Gönderilme anı yazılırsa **İptal et**'ten önce okunmuş bir SSE durumu, sonra geldiği için kanalı bir saniyeliğine yeniden "Gönderiliyor" gösterir. Ticket [14](../issues/14-canli-takip.md).
- [ ] **Durum ve sayılar aynı anlık görüntüden okunur** (tek sorgu veya `REPEATABLE READ`). İki ayrı sorguda araya giren gönderim, yedi sayının toplamını hedeften farklı yapar. Ticket [14](../issues/14-canli-takip.md).
- [ ] **`GET /api/campaigns/:id` her zaman Postgres'ten okur**, saniyelik SSE okumasının sonucunu paylaşmaz. Ekran her değişiklikten sonra bu yanıtı ister ve kendi değişikliğini görmelidir. Ticket [14](../issues/14-canli-takip.md).
- [ ] **Durum değiştiren her istek, işlem commit olduktan sonra kampanyanın tam halini döner.** Farklı gövde, işlem başarılı olsa da ekranda hata gösterir. Ticket [04](../issues/04-istekten-kitleye.md), [06](../issues/06-duzenleme.md), [20](../issues/20-iptal.md).
- [ ] **`wait` yalnızca bekleyeni olan `sending` kanalda doludur.** 401 ve 403'te `until` sonraki deneme anıdır ve her denemede ilerler. Ticket [12](../issues/12-provider-hatalari.md).
- [ ] **Tamamlanan kampanyada SSE açık kalır**, `awaiting` 0 olana kadar değişiklik yollar. Bağlantıyı ekran kapatır. Ticket [14](../issues/14-canli-takip.md).
- [ ] **Her hata yanıtı `{"code": "…"}` gövdesi taşır**, istek sınırı (429) dahil. Ticket [02](../issues/02-proje-iskeleti.md).

## Kurulum

- [ ] **nginx, `/events` yolunda tamponlama yapmaz** (`proxy_buffering off`) ve okuma zaman aşımı 15 saniyelik `ping`'den uzundur. Yoksa canlı ekran susar ve her 35 saniyede yeniden bağlanır. Ticket [02](../issues/02-proje-iskeleti.md).
- [ ] **nginx, bilinmeyen yolda `index.html` döner.** `/campaigns/:id` adresi yenilenince 404 olmamalıdır. Ticket [02](../issues/02-proje-iskeleti.md).
- [ ] **Go testi örnek yanıtlar üretir**, bunlar `web/src/api/schema.ts` ile denetlenir (D53). Ticket [04](../issues/04-istekten-kitleye.md).
- [ ] **`web/` testleri Playwright'tan jsdom'a taşınır** (D53). `playwright`, `@vitest/browser-playwright` ve `vitest-browser-react` kaldırılır; `web/Dockerfile` Chromium kurmaz. Yalnızca yerleşim ölçen testler silinir, çünkü jsdom'da her zaman geçerler ([ADR 0026](../adr/0026-arayuz-kutuphaneleri.md)). Ticket [02](../issues/02-proje-iskeleti.md).
- [ ] **`web/` testi yolladığı istek gövdelerini `internal/contract/testdata/api/` altındaki örneklerle karşılaştırır**, Go testi aynı dosyaları okur (D60). Backend bilinmeyen alanı reddettiği için bir yazım farkı düğmeyi tamamen bozar. Ticket [04](../issues/04-istekten-kitleye.md).

## Ekranda değişecekler

Prototip onaylandıktan sonra değişen kararlar. Backend yazılırken `web/` buna uydurulur.

- [ ] **Tekrar dene `{"run": generation.run}` yollar** (`actions.ts`, `retry-notice.tsx`, `stopped.tsx`). Boş gövde 400 alır. Ticket [05](../issues/05-icerik-uretimi.md).
- [ ] **"Yazım yarıda kaldı" yazısı `restarted` alanına bağlanır** (`live-writing.tsx`, `schema.ts`). `run` artık sıfırlanmadığı için `run > 1`, her **Tekrar dene**'den sonra bu yazıyı yanlışlıkla gösterir. Ticket [05](../issues/05-icerik-uretimi.md).
- [ ] **`generation.run` 0 olabilir** (kuyrukta, daha başlamamış). `schema.ts` bugün yalnızca pozitif sayı kabul eder ve ekran yanıtı reddeder. Ticket [04](../issues/04-istekten-kitleye.md).
- [ ] **Kampanya oluştururken `generation_in_progress` artık yutulmaz** (`request-form.tsx`, sahte API). Aynı key 200 döner. Ticket [04](../issues/04-istekten-kitleye.md).
- [ ] **Metin kutuları sınırı bilir:** istek 2.000, talimat 500 karakter. Yoksa uzun metin genel bir hata gösterir. Ticket [04](../issues/04-istekten-kitleye.md), [06](../issues/06-duzenleme.md).

- [ ] **Durdur, Devam et ve Bitir yerine tek İptal et** (D44). Karar kutusu, geri sayım, "Karar bekliyor" yazısı ve bu kampanyaları listenin başına alma kalkar. `schema.ts`, `actions.ts`, `use-channel-control.tsx`, `delivery-card.tsx`, sahte API senaryoları ve testleri değişir. Ticket [20](../issues/20-iptal.md).
- [ ] **İptal edilen kanal nedenini gösterir:** pazarlamacı, metin herkeste reddedildi veya provider isteği reddetti. Ticket [20](../issues/20-iptal.md).
- [ ] **Yeni AI hata kodları** `refused` ve `interrupted` ile API kodları `not_editable` ve `not_launchable` için Türkçe metin (`web/src/lib/messages.ts`). Yoksa ekran genel mesaj gösterir. Ticket [05](../issues/05-icerik-uretimi.md), [09](../issues/09-baslatma-ve-hazirlama.md).
- [ ] **Hedefi 0 olan kanal** takipte tamamlanmış ve boş görünür; izinler hazırlama sırasında kapanırsa olur (D18). Ticket [14](../issues/14-canli-takip.md).
