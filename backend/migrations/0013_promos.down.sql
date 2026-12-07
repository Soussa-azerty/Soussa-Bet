-- Reverses 0013.
ALTER TABLE payments DROP COLUMN promotion_id;
DROP TABLE bonus_wagering, bonus_grants, promo_opt_ins, promotions;
DROP SEQUENCE ref_bn;
