# Frontend'in backend'den beklediği değişiklikler

Arayüz sahte API'yle bitirilirken ortaya çıkan ve backend yazılırken uygulanması gereken işler. API'nin tek kaynağı [spec.md](../spec.md)'dir; alan ve kodlar oradadır. Burada yalnızca **ne yapılacağı, yapılmazsa ekranda ne bozulacağı ve hangi ticket'ta yapılacağı** yazar. İş bitince satır işaretlenir.

## Sözleşmeye eklenenler

Spec §8'e yazıldı, backend bu adları üretmelidir.

- [x] **`issues[].code`**: `too_long`, `empty`, `unknown_variable`, `link_not_allowed`, `discount_changed`. Ticket [05](../issues/05-icerik-uretimi.md).
- [x] **`blocked[].reason`**: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`. Ticket [21](../issues/21-kapali-adresler.md).
- [x] **`delivery.reasons[].reason`**: Atlanan, başarısız ve doğrulanamayanların kodları. Bilinmeyen kod ekranda "Diğer nedenler" olur, sayı kaybolmaz. Ticket [11](../issues/11-izin-degisimi.md), [12](../issues/12-provider-hatalari.md), [19](../issues/19-teslim-sonucu.md), [20](../issues/20-iptal.md).
- [x] **`unrecognized_error` ve `unresolved_variable`**: Yeni başarısızlık nedenleri. Türkçe metinleri [23](../issues/23-web-yeni-sozlesme.md)'te eklenir. Ticket [10](../issues/10-gonderim.md), [19](../issues/19-teslim-sonucu.md).
- [x] **`draft.replay`**: Bağlantı açılırken gönderilen eski parçalarda `true`. Yoksa yenilenen sayfa metni baştan harf harf yazar. Ticket [05](../issues/05-icerik-uretimi.md).
- [x] **`cancel`**: Gövdesi `{}`. Yanıtta `delivery.status` `sending`, `cancelling`, `cancelled` veya `completed`, neden `delivery.cancel_reason` alanındadır. Ticket [20](../issues/20-iptal.md).

## Davranışlar

- [x] **`server_time`, verinin veritabanından okunduğu andır (DB saati), yanıtın gönderildiği an değil.** Ekran, elindekinden eski `server_time` taşıyan durumu atar. Gönderilme anı yazılırsa **İptal et**'ten önce okunmuş bir SSE durumu, sonra geldiği için kanalı bir saniyeliğine yeniden "Gönderiliyor" gösterir. Ticket [14](../issues/14-canli-takip.md).
- [x] **Durum ve sayılar aynı anlık görüntüden okunur** (tek sorgu veya `REPEATABLE READ`). İki ayrı sorguda araya giren gönderim, yedi sayının toplamını hedeften farklı yapar. Ticket [14](../issues/14-canli-takip.md).
- [x] **`GET /api/campaigns/:id` her zaman Postgres'ten okur**, saniyelik SSE okumasının sonucunu paylaşmaz. Ekran her değişiklikten sonra bu yanıtı ister ve kendi değişikliğini görmelidir. Ticket [14](../issues/14-canli-takip.md).
- [x] **Durum değiştiren her istek, işlem commit olduktan sonra kampanyanın tam halini döner.** Farklı gövde, işlem başarılı olsa da ekranda hata gösterir. Ticket [04](../issues/04-istekten-kitleye.md), [06](../issues/06-duzenleme.md), [20](../issues/20-iptal.md).
- [x] **`wait` yalnızca bekleyeni olan `sending` kanalda doludur.** 401 ve 403'te `until` sonraki deneme anıdır ve her denemede ilerler. Ticket [12](../issues/12-provider-hatalari.md).
- [x] **Tamamlanan kampanyada SSE açık kalır**, `awaiting` 0 olana kadar değişiklik yollar. Bağlantıyı ekran kapatır. Ticket [14](../issues/14-canli-takip.md).
- [x] **Her hata yanıtı `{"code": "…"}` gövdesi taşır**, istek sınırı (429) dahil. Ticket [02](../issues/02-proje-iskeleti.md).

## Kurulum

- [x] **nginx, `/events` yolunda tamponlama yapmaz** (`proxy_buffering off`) ve okuma zaman aşımı 15 saniyelik `ping`'den uzundur. Yoksa canlı ekran susar ve her 35 saniyede yeniden bağlanır. Ticket [02](../issues/02-proje-iskeleti.md).
- [x] **nginx, bilinmeyen yolda `index.html` döner.** `/campaigns/:id` adresi yenilenince 404 olmamalıdır. Ticket [02](../issues/02-proje-iskeleti.md).
- [x] **Go testi örnek yanıtlar üretir**, bunlar `web/src/api/schema.ts` ile denetlenir (D53). Web tarafı hazır (`contract.test.tsx`), dosyaları Go testi yazacak. Ticket [04](../issues/04-istekten-kitleye.md).
- [x] **`web/` testi yolladığı istek gövdelerini `backend/internal/contract/testdata/api/` altındaki örneklerle karşılaştırır**, Go testi aynı dosyaları okur (D60). Backend bilinmeyen alanı reddettiği için bir yazım farkı düğmeyi tamamen bozar. Web tarafı hazır (`contract.test.tsx`), Go tarafı bekliyor. Ticket [04](../issues/04-istekten-kitleye.md).

## Ekranda değişecekler

Bu işler bitti: [22](../issues/22-web-testleri-jsdom.md) ve [23](../issues/23-web-yeni-sozlesme.md).
