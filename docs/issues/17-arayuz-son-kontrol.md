# 17: Arayüzü son haline getirme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7, §8; D8, D37, D49, D52

## Ne yapılacak

Oluşturma, düzenleme ve takip ekranları tutarlı, erişilebilir ve dayanıklı olur.

## Önce bitmesi gerekenler

- [06: Kitleyi ve metinleri düzeltme](06-duzenleme.md)
- [20: Gönderimi durdurma ve bitirme](20-durdurma.md)
- [21: Kapalı adresler](21-kapali-adresler.md)

## Dikkat

- Her ekran kendi ticket'ında çalışır halde gelir; burada bütünlük ve uç durumlar ele alınır.

## Kabul kriterleri

- [ ] Bütün akış yalnızca klavyeyle tamamlanabilir
- [ ] Telefon genişliğinde yatay taşma olmaz
- [ ] Yükleniyor, boş, hata, bağlantı koptu, durduruldu ve "tamamlandı ama sonuç bekleyen var" durumlarının hepsi tasarlanmıştır
- [ ] Çok uzun istek, konu ve paragraf düzeni bozmaz
- [ ] Akan metin ekran okuyucuyu her parçada kesmez; yalnızca D52'deki dönüm noktaları duyurulur
- [ ] `web-design-guidelines` ve `break-ui` bulguları giderilir veya nedeni yazılır
