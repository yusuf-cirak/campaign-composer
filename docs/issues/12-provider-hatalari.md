# 12: Provider hataları ve tekrar deneme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Gönderim zinciri, Hata sınıfları); D19, D21, D44, D58

## Ne yapılacak

Provider hata verdiğinde yalnızca işe yarayacak tekrarlar yapılır. Hatalı kişiler diğerlerinin gönderimini yavaşlatmaz. 429'da kanal, istenen süre kadar durur ve neden ekranda görünür.

## Önce bitmesi gerekenler

- [11: Gönderim sırasında değişen izinler](11-izin-degisimi.md)
- [19: Teslim sonuçları webhook ve kontrol işiyle gelir](19-teslim-sonucu.md)

## Dikkat

- Retry yalnızca bizim kodumuzdadır; HTTP istemcisi kendi başına tekrar etmez.
- D21 tablosunun her satırı ayrı bir test olur. İptal 20'de, adres kapatma 21'dedir.
- 400 kişiyi göstermiyorsa bu ticket kanalı `cancelling` yapar; kalanların kapatılması 20'dedir.

## Kabul kriterleri

- [ ] `Retry-After` iki formatta da uygulanır; süre dolmadan o kanala hiçbir kampanyadan istek gitmez
- [ ] Eksik, bozuk veya geçmiş tarihli `Retry-After` varsayılan beklemeye düşer
- [ ] 429, 503 ve bağlantı hatası kimsenin deneme hakkını azaltmaz
- [ ] 503 sürerken kanalın bekleme süresi 60 saniyeye kadar uzar; düzelince gönderim sürer
- [ ] Telefona ulaşılamayan kişi 1, 5 ve 15 dakika sonra denenir, sonra `failed` olur
- [ ] Geciken email için ikinci istek gitmez
- [ ] 50 kişi sürekli hata alırken, ilk gönderim bekleyen her turda en az 90 ilk gönderim gider
- [ ] Kanal hep doluyken de zamanı gelen tekrarlar yapılır
- [ ] Yalnızca tekrarı kalan kampanyalar, ilk gönderim bekleyen varken 10 turdan en fazla birini alır
- [ ] Kalıcı adres hatası tekrar denenmez ve `failed` olur
- [ ] STOP `skipped` olur, spam şikâyetinde gönderim `delivered` kalır; ikisi de yalnızca o kanalın iznini kapatır
- [ ] İzin değiştiricinin geçici kapattığı izne STOP veya spam şikâyeti gelirse izin 2 dakika sonra geri açılmaz
- [ ] Üç kişiyi gösteren 400'de yalnızca o üçü `failed` olur, diğer 97 kişiye mesaj gider
- [ ] İstekte olmayan bir kişiyi gösteren 400 kanalı iptal etmez, durdurur
- [ ] 503'teki `Retry-After` kendi beklememizden uzunsa uygulanır
- [ ] Provider'ın hata biçiminde olup kişiyi göstermeyen 400'de yalnızca o kampanyanın o kanalı iptal edilir
- [ ] HTML gövdeli 400, 3xx ve listede olmayan 4xx kanalı durdurur; kanal iptal edilmez, kimsenin hakkı yanmaz, düzelince gönderim sürer
- [ ] Kanalda hiç teslim yokken batch'in tamamı tanınmayan hata alırsa kanal bir dakika durur; bir teslim varsa durmaz
- [ ] 408 ve tanınmayan sonuç belirsiz sayılır; gövdesi okunamayan 202 kabul sayılır ve ikinci istek gitmez
- [ ] 400 gövdesindeki telefon ve email loglarda, span'lerde ve River'ın hata kaydında bulunmaz
- [ ] Başlatmadan 24 saat sonra bekleyen kişi `failed` olur
- [ ] 401 kanalı bekletir, kimseyi `failed` yapmaz; düzelince gönderim sürer
