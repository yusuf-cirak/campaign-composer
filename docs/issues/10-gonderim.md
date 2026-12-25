# 10: Mesajları limite uyarak gönderme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Gönderim zinciri, Bitiş); D14, D15, D17, D19, D20

## Ne yapılacak

Hazırlanan gönderimler mock provider'a gider ve kampanya tamamlanır. Kaç worker çalışırsa çalışsın kanal başına saniyede 100 mesaj aşılmaz.

## Önce bitmesi gerekenler

- [08: Gerçekçi mock provider](08-mock-provider.md)
- [09: Kampanyayı başlatma ve alıcıları hazırlama](09-baslatma-ve-hazirlama.md)

## Dikkat

- Sıra alma ölçümü D20'dedir: geç kalan worker sırasını bırakmazsa limit iki katına çıkar.
- Önce küçük bir denemeyle River doğrulanır: kanal başına tek iş, işi tamamlarken sonrakini açma, çöken işin kurtarılması ve takılan işin sonradan uyanması. Biri çalışmazsa kullanıcıya dönülür.
- Bu ticket hatasız provider'ı kapsar; hatalar 12 ve 13'tedir.

## Kabul kriterleri

- [ ] 5.000 email'lik kampanya tamamlanır ve provider tam 5.000 farklı mesaj alır
- [ ] 5 worker ile herhangi bir 1 saniyede kanal başına en fazla 100 mesaj gönderilir
- [ ] Sırasına geç kalan worker'ın göndermediği testle gösterilir
- [ ] 3 worker açıkken bir kanalda aynı anda tek gönderim işi çalışır
- [ ] Yerine başka iş başlamış, sonradan uyanan işin sonucu yazılmaz ve sayaç iki kez artmaz
- [ ] Zincir tam biterken başlatılan kampanya en geç 10 saniyede gönderilmeye başlar
- [ ] SMS duraklatıldığında email devam eder
- [ ] 1 milyon satırda bir batch'in bütün veritabanı süresi ölçülür (eşit paylı seçim ve izin sorgusu dahil) ve [ADR 0008](../adr/0008-kanal-basina-tek-zincir.md) dosyasına yazılır
- [ ] 5.000 kişilik kampanya sürerken başlatılan 50 kişilik kampanya 10 saniyede biter
- [ ] İki büyük kampanya aynı kanalı eşit paylaşır; 100 kişilik pay boş kalmaz
- [ ] Sayaçların toplamı her an gönderim satırı sayısına eşittir
- [ ] İsmi boş müşteriye "Değerli Müşterimiz" yazılır; işlenmemiş değişken içeren mesaj gitmez
