# 10: Mesajları limite uyarak gönderme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Gönderim zinciri); D14, D15, D17, D19, D20, D42, D54

## Ne yapılacak

Hazırlanan gönderimler mock provider'a gider ve provider hepsini kabul eder. Her istek tek kampanyaya aittir. Kaç worker çalışırsa çalışsın kanal başına saniyede 100 mesaj aşılmaz.

## Önce bitmesi gerekenler

- [08: Gerçekçi mock provider](08-mock-provider.md)
- [09: Kampanyayı başlatma ve alıcıları hazırlama](09-baslatma-ve-hazirlama.md)

## Dikkat

- Sıra alma ölçümü D20'dedir: geç kalan worker sırasını bırakmazsa limit iki katına çıkar.
- Önce küçük bir denemeyle River doğrulanır: kanal başına tek iş, işi tamamlarken sonrakini açma, çöken işin kurtarılması ve takılan işin sonradan uyanması. Biri çalışmazsa kullanıcıya dönülür.
- Bu ticket hatasız provider'ı kapsar ve gönderimleri `provider_sent` durumuna getirir. Teslim sonucu ve kampanyanın tamamlanması 19'da, hatalar 12 ve 13'tedir.

## Kabul kriterleri

- [ ] 5.000 email'lik kampanyada provider tam 5.000 farklı mesaj alır ve bütün gönderimler `provider_sent` olur
- [ ] Bir istekte yalnızca tek kampanyanın tek kanalının kişileri bulunur
- [ ] 5 worker ile herhangi bir 1 saniyede kanal başına en fazla 100 mesaj gönderilir
- [ ] Sırasına geç kalan worker'ın göndermediği testle gösterilir
- [ ] 3 worker açıkken bir kanalda aynı anda tek gönderim işi çalışır
- [ ] Yerine başka iş başlamış, sonradan uyanan işin sonucu yazılmaz ve sayaç iki kez artmaz
- [ ] Zincir tam biterken başlatılan kampanya en geç 10 saniyede gönderilmeye başlar
- [ ] SMS duraklatıldığında email devam eder
- [ ] 1 milyon satırda bir batch'in bütün veritabanı süresi ölçülür (kampanya seçimi ve izin sorgusu dahil) ve [ADR 0008](../adr/0008-kanal-basina-tek-zincir.md) dosyasına yazılır
- [ ] 5.000 kişilik kampanya sürerken başlatılan 50 kişilik kampanyanın mesajları 10 saniyede provider'a gider
- [ ] İki büyük kampanya turları sırayla alır
- [ ] Sayaçların toplamı her an gönderim satırı sayısına eşittir
- [ ] İsmi boş müşteriye "Değerli Müşterimiz" yazılır; işlenmemiş değişken içeren mesaj gitmez
- [ ] İşlenmemiş değişken içeren mesajın nedeni `unresolved_variable` olur
