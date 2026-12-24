# 10: Mesajları limite uyarak gönderme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Gönderim döngüsü, Bitiş); D14, D17, D19, D20

## Ne yapılacak

Hazırlanan gönderimler mock provider'a gider ve kampanya tamamlanır. Kaç worker çalışırsa çalışsın kanal başına saniyede 100 mesaj aşılmaz.

## Önce bitmesi gerekenler

- [08: Gerçekçi mock provider](08-mock-provider.md)
- [09: Kampanyayı başlatma ve alıcıları hazırlama](09-baslatma-ve-hazirlama.md)

## Dikkat

- Sıra alma ölçümü D20'dedir: geç kalan worker sırasını bırakmazsa limit iki katına çıkar.
- Bu ticket hatasız provider'ı kapsar; hatalar 12 ve 13'tedir.

## Kabul kriterleri

- [ ] 5.000 email'lik kampanya tamamlanır ve provider tam 5.000 farklı mesaj alır
- [ ] 5 worker ile herhangi bir 1 saniyede kanal başına en fazla 100 mesaj gönderilir
- [ ] Sırasına geç kalan worker'ın göndermediği testle gösterilir
- [ ] Aynı gönderimi iki worker sahiplenemez
- [ ] Süresi dolmuş sahiplikle yazılan sonuç kabul edilmez
- [ ] SMS duraklatıldığında email devam eder
- [ ] Büyük kampanya sürerken başlatılan küçük kampanya onun bitmesini beklemez
- [ ] Sayaçların toplamı her an gönderim satırı sayısına eşittir
- [ ] İsmi boş müşteriye "Değerli Müşterimiz" yazılır; işlenmemiş değişken içeren mesaj gitmez
