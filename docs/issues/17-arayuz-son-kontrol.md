# 17: Arayüzü son haline getirme

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7, §8; D8, D37, D49, D52

## Ne yapılacak

Oluşturma, düzenleme ve takip ekranları tutarlı, erişilebilir ve dayanıklı olur.

## Önce bitmesi gerekenler

- [06: Kitleyi ve metinleri düzeltme](06-duzenleme.md)
- [20: Gönderimi iptal etme](20-iptal.md)
- [21: Kapalı adresler](21-kapali-adresler.md)

## Dikkat

- Her ekran kendi ticket'ında çalışır halde gelir; burada bütünlük ve uç durumlar ele alınır.

## Kabul kriterleri

- [x] Bütün akış yalnızca klavyeyle tamamlanabilir
  - `flow.test.tsx`: "from request to launch and cancel with the keyboard alone", "the keyboard stays in the card when its button goes"
- [x] Telefon genişliğinde yatay taşma olmaz
  - Gözle ve ölçerek: 25 mock senaryosu, adımları ve pencereleriyle 320, 390, 768 ve 1280 px'te 212 kontrol, taşma yok
- [x] Yükleniyor, boş, hata, bağlantı koptu, iptal edildi ve "tamamlandı ama sonuç bekleyen var" durumlarının hepsi tasarlanmıştır
  - `app.test.tsx`: "a server that is down shows loading, then an error…"; `preparation.test.tsx`: "history is shown newest first and says when it is empty"; `tracking.test.tsx`: "a lost connection keeps the numbers with their time", "a cancelled channel says why…", "finished with results still coming…"
- [x] Çok uzun istek, konu ve paragraf düzeni bozmaz
  - `flow.test.tsx`: "codes and lengths the screen did not expect are shown, not dropped"; `en-kotu-veri` senaryosu dört genişlikte ölçüldü
- [x] Akan metin ekran okuyucuyu her parçada kesmez; yalnızca D52'deki dönüm noktaları duyurulur
  - `preparation.test.tsx`: "screen readers hear milestones, not letters"; `flow.test.tsx`: "a campaign that stops is heard"
- [x] `web-design-guidelines` ve `break-ui` bulguları giderilir veya nedeni yazılır
  - Aşağıdaki "Bulgular"

## Bulgular

Giderilenler:

- İşlem düğmesi basılınca kapanıyor, klavye odağı kayboluyordu. Odak artık düğmenin kartında kalır.
- İstek reddedilince veya kitle hazırlanamayınca ekran okuyucu duymuyordu. Odak yeni ekranın başlığına geçer.
- 320 px'te "Bu koşul olmadan devam et" sayfayı taşırıyor, "Mesajlar", "Gönderilemiyor" ve "Gönderilecek" kutusuna sığmıyordu.
- İstek ve talimat kutularında `name` ve `autocomplete` yoktu.

Bilerek bırakılanlar:

- **Gönder düğmesi boş metinde kapalıdır.** Boş istek AI çağrısı başlatmamalıdır.
- **Durum çubuğu `width` ile hareket eder.** En fazla yedi parçadır ve saniyede bir değişir; `transform` parçaları birbirinden ayırır.
- **Adım numarası adreste değildir.** Hangi adımın açık olduğu kampanyanın durumundan çıkar (D50).
- **50 satırlık geçmiş sanallaştırılmaz.** Liste sunucuda 50 ile sınırlıdır.
- **Yarım kalan istek metni sayfadan çıkınca uyarı vermez.** Uyarı yalnızca elle düzeltilen mesajlardadır.
